# Open_im_quickstart
自己的一个学习项目，学习如何一步一步开发出一个open_im

## 第 0 步：准备 Windows x64 开发环境

业务代码从零开始手写。`learning/other_projects/open-im-server-main` 仅供对照，不参与构建，也不需要上传。`scripts/deps` 是本机中间件启动工具，不是 OpenIM 服务端入口。

在项目根目录打开 PowerShell。**本机已初始化，平时从第二条命令开始。**

```powershell
.\setup.ps1             # 仅首次克隆或缺少工具时执行，需要联网
. .\env.ps1             # 每个新终端执行，注意第一个点后有空格
go version
mage -version
go run ./scripts/deps  # 需要中间件时再启动
```

看到五个 `OK` 和 `Ready` 后，保持该终端开启。按 `Ctrl+C` 停止，数据保留在 `.local/data/`，服务日志在 `.local/logs/`。另开一个 PowerShell 终端写代码，或复查连接：

```powershell
. .\env.ps1
go run ./scripts/deps -check
```

## 依赖与配置

- Go 1.26.12、Mage 1.17.2、Temurin JRE 17 和中间件都在 `.local/`，不需要 Docker 或管理员权限。`env.ps1` 只修改当前终端的环境，不写系统 PATH。
- `go.mod` 和 `go.sum` 沿用参考项目的依赖版本。手写时把项目内部的 `github.com/openimsdk/open-im-server/v3/...` 换成 `github.com/zhangke-0504/Open_im_quickstart/...`。`github.com/openimsdk/protocol`、`tools`、`gomake` 等外部依赖保持不变。
- 目前预装了后续章节的依赖。暂时不要执行 `go mod tidy`，它会移除尚未在代码中引用的模块。可以用 `go mod verify` 检查缓存。

| 服务 | 本机版本 | 本机地址 | 应用配置 |
| --- | --- | --- | --- |
| MongoDB | 7.0.26 | `127.0.0.1:37017` | `config/mongodb.yml`，数据库 `openim_v3` |
| Redis | 7.0.15（Windows 社区构建） | `127.0.0.1:16379` | `config/redis.yml` |
| etcd | 3.5.21 | `127.0.0.1:12379` | `config/discovery.yml` |
| Kafka | 3.6.2，单节点 KRaft | `127.0.0.1:19094` | `config/kafka.yml` |
| MinIO | RELEASE.2024-01-13T07-53-03Z | `127.0.0.1:10005`，控制台 `19090` | `config/minio.yml`，桶 `openim` |

参考项目的 Redis 镜像为 7.0.0；本机使用同一系列的 Windows 构建。Kafka 3.5.1 在 Windows 下会遇到 KRaft 文件锁问题（Apache KAFKA-14273），因此改用 3.6.2。客户端端口与参考项目一致；另需保留 etcd 对等端口 `12380` 和 Kafka 控制器端口 `19095`。

此环境只用于本机学习。MongoDB、Redis、MinIO 的密码由 `setup.ps1` 随机生成，保存在对应的本地配置中；仓库只提交 `*.example.yml` 模板。保留数据时请同时保留对应配置和 `.local/mongo-admin.txt`。不要把这些文件或服务暴露到公网。
