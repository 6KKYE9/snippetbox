# SnippetBox

又忘了三个月前那个 git 命令怎么写？聊天记录翻了八页没找到？我受够了，所以写了这玩意。

它就是个命令行版的"代码片段抽屉"：存命令、存正则、存那段你总也记不住的 SQL，想用的时候搜一下、复制到剪贴板，完事。数据就一个 JSON 文件扔在本地，不上云、不注册、不联网，关掉电脑也还在。

## 能干嘛

- 存代码片段和命令，带标题 / 语言 / 标签 / 备注，想怎么标怎么标
- 多行内容直接 `-c` 塞，或者管道喂进去（`cat file | snippetbox save ...`）
- 一个片段打多个标签，按标签筛，不用硬记它叫啥
- 全文搜：标题、内容、备注、语言全都能捞出来
- `copy` 一把送到系统剪贴板（Win / macOS / Linux 都行）
- `export` 导出 JSON 备份，换电脑不丢
- 终端彩色输出，晚上盯着不瞎眼

## 装上就能跑

```bash
go build -o snippetbox .
# 或者偷懒直接
go run . <命令>
```

需要 Go 1.21 往上。

## 怎么用

### 存一条

```bash
# 直接给内容
snippetbox save -title "git 撤销提交" -lang bash -tag git -tag vcs -c 'git reset --soft HEAD~1'

# 从文件 / 管道读
cat code.go | snippetbox save -title "我的代码" -lang go -tag demo
```

### 翻出来 / 搜

```bash
snippetbox list                  # 全列
snippetbox search -q reset       # 关键字搜
snippetbox search -tag git       # 按标签筛
snippetbox tags                  # 看看自己都打了哪些标签
```

### 看详情 / 复制

```bash
snippetbox show <id>             # 看完整内容
snippetbox copy <id>             # 直接进剪贴板
```

### 最近存了啥

```bash
snippetbox recent          # 最近 10 条
snippetbox recent -n 5     # 最近 5 条
```

### 改 / 删

```bash
snippetbox edit <id> -title "新标题" -tag a -tag b
snippetbox rm <id>
```

### 备份 / 清空

```bash
snippetbox export -o snippets.json   # 导出
snippetbox reset --yes               # 清空（会二次确认，别手滑）
```

## 数据存哪

默认在 `~/.snippetbox/snippets.json`。想换地方设个环境变量就行：

```bash
export SNIPPETBOX_HOME=/path/to/data
snippetbox list
```

## License

MIT。随便用，出事了别找我。
