# Leap Sync

跨平台桌面同步工具，支持本地目录或文件与多个云盘目标双向同步。

## 功能

- 支持 OneDrive、Google Drive、iCloud 和本地目录。
- 支持实时监听、定时同步和系统托盘运行。
- 保留冲突副本，提供目标故障隔离和批量删除保护。
- 支持导入导出规则与设置，方便跨设备迁移。

## 运行

需要 Go 1.27.3 或更高版本。

```bash
go run .
```

## 构建

Windows x64

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o build/Leap-Sync.exe .
```

macOS 应用和 DMG

```bash
go run github.com/egoist/mygo/cmd/mygo@v0.11.1 build
```

## 测试

```bash
go test ./...
```

设计说明见 [架构文档](docs/architecture.md)，版本记录见 [更新日志](CHANGELOG.md)。
