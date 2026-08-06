# SnippetBox

本地代码片段与命令速查管理器，数据以 JSON 文件存在本地（`~/.snippetbox/snippets.json`）。

## 功能

- 保存带标题、语言、标签、备注的代码片段或命令
- 多行内容：支持 `-c` 直接给，或从管道读（`cat file | snippetbox save ...`）
- 每条可打多个标签，按标签筛选
- 全文搜索：标题、内容、备注、语言都能检索
- `copy` 把内容送到系统剪贴板（Windows/macOS/Linux）
- `export` 导出全部片段为 JSON 备份
- 彩色终端输出

## 构建

```bash
go build -o snippetbox .
# 或直接运行
go run . <命令>
```

需要 Go 1.21 及以上。

## 用法

### 保存片段

```bash
# 直接给内容
snippetbox save -title "git 撤销提交" -lang bash -tag git -tag vcs -c 'git reset --soft HEAD~1'

# 从文件/管道读取内容
cat code.go | snippetbox save -title "我的代码" -lang go -tag demo
```

### 搜索与浏览

```bash
snippetbox list                  # 列出全部
snippetbox search -q reset       # 关键字搜索
snippetbox search -tag git       # 按标签筛选
snippetbox tags                  # 查看所有标签
```

### 查看与复制

```bash
snippetbox show <id>             # 查看详情与完整内容
snippetbox copy <id>             # 复制内容到剪贴板
```

### 最近保存

```bash
snippetbox recent          # 最近 10 条
snippetbox recent -n 5     # 最近 5 条
```

### 修改与删除

```bash
snippetbox edit <id> -title "新标题" -tag a -tag b
snippetbox rm <id>
```

### 导出与清空

```bash
snippetbox export -o snippets.json   # 导出备份
snippetbox reset --yes               # 清空全部（需确认）
```

## 数据存储位置

默认在用户主目录下的 `.snippetbox/snippets.json`。
可用环境变量 `SNIPPETBOX_HOME` 改数据目录：

```bash
export SNIPPETBOX_HOME=/path/to/data
snippetbox list
```

## License

MIT
