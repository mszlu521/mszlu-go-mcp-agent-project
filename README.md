# Go MCP 售后证据服务

本项目实现一条本机 MCP stdio 流程：Host 启动 Go Server 子进程、发现唯一只读工具、验证工具与参数、读取有来源版本的合成售后证据。运行手册通过 `go:embed` 编入程序，示例不连接模型、网站数据库、用户身份、真实订单、支付、退款或公网服务。

## 环境和干净运行

最低要求 Go 1.23.1。依赖由 `go.mod` 与 `go.sum` 固定；首次下载需要 Go module proxy。克隆课程源码仓库后，在仓库根目录运行以下命令（PowerShell 与 bash/zsh 相同）：

    go version
    go test -count=1 ./...
    go vet ./...
    go run .

预期测试通过，最后命令输出 `RUNBOOK-ACCESS-001`、`after-sales-evidence-v1` 和客服下一步指引。`go run .` 运行 Host，MCP SDK 再启动 `go run . --server` 子进程；Host 负责协议会话和子进程正常关闭。不要直接在普通终端运行 `go run . --server` 后向其 stdin 输入文字，stdio 上承载的是 MCP 帧。

## 实际完成的调用

1. Host 通过 MCP initialize 建立会话。
2. Host 用 `tools/list` 读取 Server 当前声明的能力。
3. Host 的 allowlist 和 `validatePlan` 拒绝未知工具、额外参数、越界查询及非整数 limit。
4. Host 通过 `tools/call` 调用 `search_support_runbook`。
5. Server 在处理函数再次校验输入，从有版本的合成资料中检索并返回结构化结果。
6. Host 验证 `isError`、JSON 结构和 16 KiB 结果预算，再输出 JSON。

未命中资料时返回 `RUNBOOK-REVIEW-001`，提示人工核验。关键词检索是教学基线，不是语义检索或模型判断。

## 测试清单

- `TestRunbookSearchReturnsVersionedEvidence` 检查真实条目和来源版本。
- `TestRunbookSearchFallsBackToHumanReview` 检查无匹配时不猜测。
- `TestRunbookSearchRejectsInvalidBounds` 检查空查询、长查询和结果范围。
- `TestHostRejectsUnknownToolAndUntrustedArguments` 检查 Host allowlist 与模型输入边界。
- `TestMCPRejectsOutOfRangeInput` 检查 Server 执行边界。
- `TestHostRejectsResultOverByteLimit` 与 `TestHostAcceptsSmallResultWithinByteLimit` 检查 Host 对结果大小的拒绝和接收路径。
- `TestMCPStdioSubprocessRoundTrip` 检查真实 Go Server 子进程、工具发现、调用和关闭。

## 平台状态和限制

跨平台命令见 `PLATFORM_COMMANDS.md`。Windows 11/amd64、Go 1.25.7 与 Linux/amd64 Alpine、Go 1.25.14 均已运行课程测试、`go vet` 和 Host 示例；macOS 使用相同的 Go 命令。

MCP schema、工具描述和 Server 声明都不是身份认证或业务授权。上线前仍需远程传输认证、TLS、租户数据权限、正式知识来源审批、日志/审计、监控、限流、版本兼容与安全审查。stdio 本地练习不能证明上述能力。
