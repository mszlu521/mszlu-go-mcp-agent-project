# Go MCP 课程跨平台命令

最低 Go 版本为 1.23.1。Windows PowerShell、macOS zsh 和 Linux bash 的 module/test/build/run 命令一致，只有工作目录命令不同。依赖下载需要访问配置的 Go module proxy；测试和示例运行不访问模型或公网服务。

## Windows PowerShell

```powershell
go version
go test -count=1 ./...
go vet ./...
go run .
```

## macOS zsh

```sh
go version
go test -count=1 ./...
go vet ./...
go run .
```

## Linux bash

```bash
go version
go test -count=1 ./...
go vet ./...
go run .
```

克隆课程源码仓库后，这些命令都从仓库根目录运行。`go run .` 是 Host 演示，会让官方 SDK 启动 Server 子进程并在 Host 关闭时结束。Windows 11/amd64、Go 1.25.7 与 Linux/amd64 Alpine、Go 1.25.14 均已运行上述命令；macOS 使用相同的 Go 指令。
