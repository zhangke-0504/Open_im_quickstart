// Command deps runs the Windows development dependencies, not the IM server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/openimsdk/tools/db/mongoutil"
	"github.com/openimsdk/tools/db/redisutil"
	"github.com/openimsdk/tools/discovery/etcd"
	"github.com/openimsdk/tools/s3/minio"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gopkg.in/yaml.v3"
)

// Read only the connection fields needed by the local launcher.
type config struct {
	db struct {
		Address                      []string
		Username, Password, Database string
		AuthSource                   string `yaml:"authSource"`
	}
	cache struct {
		Address  []string
		Password string
	}
	broker    struct{ Address []string }
	discovery struct{ Etcd struct{ Address []string } }
	store     struct {
		Bucket  string
		User    string `yaml:"accessKeyID"`
		Secret  string `yaml:"secretAccessKey"`
		Address string `yaml:"internalAddress"`
	}
}

func main() {
	check := flag.Bool("check", false, "test running services without starting them")
	flag.Parse()
	var c config
	for name, cfg := range map[string]any{
		"mongodb": &c.db, "redis": &c.cache, "kafka": &c.broker,
		"discovery": &c.discovery, "minio": &c.store,
	} {
		data, err := os.ReadFile("config/" + name + ".yml")
		if err != nil {
			log.Fatal(err, "; run .\\setup.ps1 first")
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			log.Fatal(name, ": ", err)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, c, *check); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

// Bootstrap MongoDB using its localhost exception, then give the application
// only readWrite on its own database. Never connect as admin to a configured host.
func initMongo(ctx context.Context, password string) error {
	const marker = ".local/data/mongo.initialized"
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	adminPwd, err := os.ReadFile(".local/mongo-admin.txt")
	if err != nil {
		return err
	}
	opts := options.Client().ApplyURI("mongodb://127.0.0.1:37017/?directConnection=true")
	client, err := mongo.Connect(ctx, opts)
	if err != nil {
		return err
	}
	defer client.Disconnect(ctx)
	err = client.Database("admin").RunCommand(ctx, bson.D{
		{Key: "createUser", Value: "root"}, {Key: "pwd", Value: string(adminPwd)}, {Key: "roles", Value: bson.A{"root"}},
	}).Err()
	// A previous interrupted bootstrap may already have created either user.
	var ce mongo.CommandError
	if err != nil && !(errors.As(err, &ce) && ce.Code == 13) {
		return err
	}
	opts.SetAuth(options.Credential{Username: "root", Password: string(adminPwd), AuthSource: "admin"})
	admin, err := mongo.Connect(ctx, opts)
	if err != nil {
		return err
	}
	defer admin.Disconnect(ctx)
	err = admin.Database("openim_v3").RunCommand(ctx, bson.D{
		{Key: "createUser", Value: "openIM"}, {Key: "pwd", Value: password}, {Key: "roles", Value: bson.A{"readWrite"}},
	}).Err()
	if err != nil && !(errors.As(err, &ce) && ce.Code == 51003) {
		return err
	}
	return os.WriteFile(marker, nil, 0600)
}

func java(args ...string) *exec.Cmd {
	flags := []string{"-Xms128m", "-Xmx512m", "-Dlog4j.configuration=file:kafka362/config/tools-log4j.properties", "-cp", "kafka362/libs/*"}
	cmd := exec.Command("./java/bin/java.exe", append(flags, args...)...)
	cmd.Dir = ".local"
	return cmd
}

func prepare() error {
	// Refuse conflicts instead of connecting to an unrelated local installation.
	for _, port := range []string{"37017", "16379", "12379", "12380", "19094", "19095", "10005", "19090"} {
		l, err := net.Listen("tcp4", "127.0.0.1:"+port)
		if err != nil {
			return err
		}
		l.Close()
	}
	if err := os.MkdirAll(".local/data/mongo", 0700); err != nil {
		return err
	}
	if _, err := os.Stat(".local/data/kafka/meta.properties"); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	uuid, err := java("kafka.tools.StorageTool", "random-uuid").Output()
	if err != nil {
		return err
	}
	cmd := java("kafka.tools.StorageTool", "format", "-t", strings.TrimSpace(string(uuid)), "-c", "../scripts/kafka.properties")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func commands(c config) map[string]*exec.Cmd {
	redis := exec.Command("./redis/redis-server.exe", "-")
	redis.Stdin = strings.NewReader(fmt.Sprintf("bind 127.0.0.1\nport 16379\nappendonly yes\ndir data\nrequirepass %q\n", c.cache.Password))
	s3 := exec.Command("./minio.exe", "server", "data/minio", "--quiet",
		"--address", "127.0.0.1:10005", "--console-address", "127.0.0.1:19090", "--certs-dir", "data/certs")
	s3.Env = append(os.Environ(), "MINIO_ROOT_USER="+c.store.User, "MINIO_ROOT_PASSWORD="+c.store.Secret)
	return map[string]*exec.Cmd{
		"redis": redis,
		"minio": s3,
		"mongodb": exec.Command("./mongo/bin/mongod.exe", "--auth", "--dbpath", "data/mongo",
			"--bind_ip", "127.0.0.1", "--port", "37017", "--wiredTigerCacheSizeGB", "0.5"),
		"etcd": exec.Command("./etcd/etcd.exe", "--data-dir=data/etcd",
			"--listen-client-urls=http://127.0.0.1:12379", "--advertise-client-urls=http://127.0.0.1:12379",
			"--listen-peer-urls=http://127.0.0.1:12380", "--initial-advertise-peer-urls=http://127.0.0.1:12380",
			"--initial-cluster=default=http://127.0.0.1:12380"),
		"kafka": java("kafka.Kafka", "../scripts/kafka.properties"),
	}
}

func run(parent context.Context, c config, checkOnly bool) error {
	if checkOnly {
		return check(parent, c, false)
	}
	if err := prepare(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	var wg sync.WaitGroup
	for name, cmd := range commands(c) {
		f, err := os.Create(".local/logs/" + name + ".log")
		if err != nil {
			return err
		}
		cmd.Dir, cmd.Stdout, cmd.Stderr = ".local", f, f
		err = cmd.Start()
		f.Close()
		if err != nil {
			return err
		}
		defer cmd.Process.Kill() // Fallback for a startup failure or an unresponsive child.
		wg.Go(func() {
			err := cmd.Wait()
			cancel(fmt.Errorf("%s exited (%v); see .local/logs/%s.log", name, err, name))
		})
	}
	// Windows delivers Ctrl+C to the shared console. Allow the databases to flush.
	defer func() {
		if parent.Err() == nil {
			return
		}
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	}()
	if err := check(ctx, c, true); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
	fmt.Println("Ready. Keep this terminal open. Press Ctrl+C to stop.")
	<-ctx.Done()
	return context.Cause(ctx)
}

func check(parent context.Context, c config, starting bool) error {
	timeout := 5 * time.Second
	if starting {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	if starting {
		if err := initMongo(ctx, c.db.Password); err != nil {
			return fmt.Errorf("MongoDB initialization: %w", err)
		}
	}
	tests := []struct {
		name string
		run  func() error
	}{
		{"MongoDB", func() error {
			return mongoutil.Check(ctx, &mongoutil.Config{Address: c.db.Address, Database: c.db.Database,
				Username: c.db.Username, Password: c.db.Password, AuthSource: c.db.AuthSource, MaxRetry: 1})
		}},
		{"Redis", func() error {
			return redisutil.Check(ctx, &redisutil.Config{Address: c.cache.Address, Password: c.cache.Password})
		}},
		{"etcd", func() error { return etcd.Check(ctx, c.discovery.Etcd.Address, "", false) }},
		{"MinIO", func() error {
			return minio.Check(ctx, &minio.Config{Endpoint: "http://" + c.store.Address,
				AccessKeyID: c.store.User, SecretAccessKey: c.store.Secret, Bucket: c.store.Bucket})
		}},
		{"Kafka", func() error {
			// A synchronous metadata request also verifies the advertised broker address.
			cfg := sarama.NewConfig()
			cfg.Version = sarama.V2_0_0_0
			cfg.Net.DialTimeout = 2 * time.Second
			cfg.Net.ReadTimeout = 2 * time.Second
			cfg.Metadata.Retry.Max = 1
			client, err := sarama.NewClient(c.broker.Address, cfg)
			if err != nil {
				return err
			}
			defer client.Close()
			return client.RefreshMetadata()
		}},
	}
	for _, t := range tests {
		for t.run() != nil {
			// Some client errors include credentials; don't print those to the terminal.
			if !starting || ctx.Err() != nil {
				return fmt.Errorf("%s not ready; see .local/logs", t.name)
			}
			time.Sleep(time.Second)
		}
		fmt.Println(t.name, "OK")
	}
	return nil
}
