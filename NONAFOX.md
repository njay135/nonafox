# NonaFox 维护指南

本仓库是 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 的定制 Fork。**先看所在分支的 [NONA_BASE](./NONA_BASE)，再选择开发、升级或发布。** 下文命令在仓库根目录的 Git Bash（Windows）或 Bash 中运行，示例以首条定制线为例。后续版本按实际基线替换，遇到命令失败先停下排查。

| 看到的名字 | 含义 |
| --- | --- |
| `upstream` → `QuantumNous/new-api` | 官方仓库，只从这里读取官方标签 |
| `origin` → `njay135/nonafox` | 定制代码、PR、发布标签都在这里 |
| `main` | 同步官方进度，不承载定制；GitHub 首页需切换到定制分支才能看到本指南 |
| `nona-v1.0.0-rc.52` | 长期分支 `nona-<官方标签>`，基于 `v1.0.0-rc.52`，沿用原 `nona` 的全部提交 |
| `v1.0.0-rc.52-nona.1` | 该基线的第 1 次定制发布示例；同一基线依次递增 `.2`、`.3`，换基线重新从 `.1` 开始 |
| `ghcr.io/njay135/nonafox:v1.0.0-rc.52-nona.1` | 镜像地址示例，只有发布任务成功后才可用；当前平台 `linux/amd64` |

## 1. 第一次接手：确认基线

已有本地仓库的维护者先执行 `git status -sb` 和 `git remote -v`，不要重复克隆。全新环境：

```bash
git clone --branch nona-v1.0.0-rc.52 git@github.com:njay135/nonafox.git
cd nonafox
git remote add upstream https://github.com/QuantumNous/new-api.git
```

`NONA_BASE` 只有一行：官方 Tag、空格、该 Tag 解引用后的完整提交号。它跟随分支提交；根目录 `VERSION` 仅在构建时写入。不要用 `main` 的 HEAD、最近的定制 Tag 或行号推断基线。

```bash
git fetch --prune --no-tags origin
git branch -r --list 'origin/nona-v*'
read -r base revision < NONA_BASE
line="nona-$base"
git fetch --no-tags upstream "refs/tags/$base"
test "$(git rev-parse 'FETCH_HEAD^{commit}')" = "$revision" && git merge-base --is-ancestor "$revision" HEAD
git diff --stat "$revision" HEAD
```

`test` 和 `merge-base` 成功时无输出，退出码应为 0。最后一条展示本分支相对官方的净改动。若有多条定制线，按实际部署的镜像版本或指定目标选分支，不能凭版本号最大就切换。其他已有克隆可在工作区干净后用 `git switch --track origin/nona-v1.0.0-rc.52` 新建本地跟踪分支；有未推送提交时先保留旧分支核对差异。

## 2. 在现有基线上定制

从目标长期分支拉出短分支，不改 `NONA_BASE`。下例先读取前一节确定的 `$line`；若刚开终端，先设置 `line=nona-v1.0.0-rc.52`。

```bash
git switch "$line"
git pull --ff-only origin "$line"
git switch -c codex/adjust-login-copy
```

先读 [AGENTS.md](./AGENTS.md)，涉及前端再读 [web/AGENTS.md](./web/AGENTS.md)。优先复用上游已有扩展点，把定制行为放在独立文件，接入上游的地方保持精简。功能、升级兼容、CI 改动分开提交，便于复查冲突。

红狐登录可从 [路由](./router/nona_router.go) → [控制器](./controller/nona_auth.go) → [服务](./service/nona_auth.go) → [账号映射](./model/nona_user_binding.go) 追踪；另见 [配置](./setting/system_setting/nona.go)、[前端](./web/src/features/nona-auth/) 和 [后台设置](./web/src/features/system-settings/auth/nona-section.tsx)。保留其他登录方式及各自开关、普通用户自动开户策略、显式绑定、MFA 和最后一种登录方式保护。

按改动范围运行检查。这个版本使用 Go 1.26.10、Bun 1.4.4，升级后以目标分支的模块、Dockerfile 和 CI 为准。全新检出先构建前端，提供 Go 所需的嵌入资源：

```bash
(cd web && bun install --frozen-lockfile && bun check -b && bun run build)
(cd web && bun run test src/features/nona-auth src/features/auth/api.test.ts)
GOWORK=off go test ./controller ./model -count=1 -run '^Test(Nona|AdminUserVerificationPolicy|HardDeleteUser)'
git diff --check
```

以上只是登录示例，不能代替项目要求的验证。涉及数据库时按项目规则用真实 SQLite、MySQL、PostgreSQL 验证；涉及认证时核对安全要求，并覆盖失败、解绑、会话失效和 MFA。提交前用 `git add -- <具体文件>` 和 `git diff --cached` 核对范围，不提交 `.env`、Cookie、密钥、数据库或内部对接资料。

```bash
git diff --cached --check
git commit -m 'feat(auth): adjust login copy'
git push -u origin HEAD
```

在 GitHub 发起 PR 时明确选择 **`njay135/nonafox` 的目标长期分支**，避免默认投到官方仓库或 `main`。按项目规则完成审查。功能分支仅推送不会触发定制分支 CI；PR 执行项目 CI，合并到长期分支后还会校验基线并执行全量 CI。需要回补旧线时只移植相关修复，逐条验证。

## 3. 升级官方版本：开新线，保留旧线

以从 `rc.52` 升级到 `rc.53` 为例，**目标版本仅为示例**。先在上游确认该 Tag 存在并阅读发布说明。GitHub 的 Sync fork 只用于同步 `main`，不能代替这一步。

```bash
old=nona-v1.0.0-rc.52
next=v1.0.0-rc.53
new="nona-$next"
git status -sb
git fetch --prune --no-tags origin
git ls-remote --exit-code --refs upstream "refs/tags/$next"
git fetch --no-tags upstream "refs/tags/$next"
target=$(git rev-parse 'FETCH_HEAD^{commit}')
git show -s --format='%H %s' "$target"
git switch -c "$new" "origin/$old"
git merge --no-ff --no-commit "$target"
```

开始前工作区必须干净，且新线在本地和远端都不存在；若已存在，切到已有分支继续，不要覆盖。`git merge` 有冲突时先 `git status`，逐项解决后按文件暂存。需要取消这次未完成的合并时用 `git merge --abort`。不能整批选 ours/theirs，也不要把新基线合回旧线。

重点核对登录路由、MFA 和会话刷新、绑定清理与迁移、前端设置与翻译，以及 `.github/workflows/` 中定制 Tag 的排除规则。核对完再写入新基线：

```bash
printf '%s %s\n' "$next" "$target" > NONA_BASE
git add -- NONA_BASE
git diff --cached --check
git diff --cached --stat "$target"
```

执行第 2 节的适用测试和升级验证。数据库升级前备份；涉及迁移时验证空库和已有数据，连续启动两次，核对绑定、唯一约束和旧用户。确认无误后保留合并历史：

```bash
git commit -m "merge: upgrade NonaFox to new-api $next"
git merge-base --is-ancestor "$target" HEAD
git diff --stat "$target" HEAD
git push -u origin "$new"
```

等新线 CI 通过后再选择是否发布。旧线、旧镜像和数据库备份保留至回滚窗口结束。若复用已存在的升级工作区，重新从官方标签取值，不能依赖上次终端里遗留的 `FETCH_HEAD`。

## 4. 发布镜像：只推一个定制标签

[定制工作流](./.github/workflows/nona.yml) 检查 `NONA_BASE`、官方标签和 Git 祖先关系，再调用[项目 CI](./.github/workflows/ci.yml)。推送 `nona-v*` 只跑检查，`image` 显示 `skipped` 是正常的。只有发布标签 `官方标签-nona.正整数` 才会在检查通过后写入 `VERSION`，用 [Dockerfile](./Dockerfile) 构建并推送 GHCR。**推代码、发镜像、部署是三个独立动作。**

先确认工作区干净、目标提交的 CI 已通过且与远端一致。下例中的 `1` 必须换成该线尚未使用的序号：

```bash
line=nona-v1.0.0-rc.52
git switch "$line"
git pull --ff-only origin "$line"
git status -sb
read -r base revision < NONA_BASE
test "$line" = "nona-$base" && test "$(git rev-parse HEAD)" = "$(git rev-parse "origin/$line")"
git ls-remote --tags --refs origin "refs/tags/$base-nona.*"
release="$base-nona.1"
git log -1 --oneline
```

确认需要发布后，对已验收的提交打标签，不使用 `git push --tags`，不移动或覆盖已发布标签：

```bash
git tag -a "$release" -m "NonaFox $release" HEAD
git push origin "refs/tags/$release"
```

在 [Actions](https://github.com/njay135/nonafox/actions) 按标签找运行记录，确认 `baseline`、`checks`、`image` 全部成功，从摘要保存镜像名、版本、摘要值（Digest）及 Git 提交号。发布使用仓库 `GITHUB_TOKEN` 的 `packages: write`，无需在代码中放令牌。若任务失败，先查看失败步骤；需改代码时用新序号重新发布。镜像非公开时需在部署机上授权登录 GHCR 后拉取。

```bash
image="ghcr.io/njay135/nonafox:$release"
docker buildx imagetools inspect "$image"
docker pull --platform linux/amd64 "$image"
```

生产 Compose 的 `new-api.image` 应指定已验证的 `ghcr.io/njay135/nonafox:<发布版本>` 或 `ghcr.io/njay135/nonafox@sha256:<摘要>`。仓库原版 `docker-compose.yml` 指向官方镜像。先在测试环境验证登录、管理和 `/api/status`，再部署相同摘要；回滚前先核对数据库兼容性，切回上一版定制镜像，不直接换成缺少红狐会话校验的官方镜像。

## 5. 本地试打包，不推送

在已提交的定制分支上运行。以下命令只打包 Git 中的 `HEAD`，不包含工作区未提交的文件，也不修改仓库内的 `VERSION`。成功后会打印临时构建目录，可以手动清理该目录。

```bash
(
  set -euo pipefail
  ctx=$(mktemp -d)
  echo "Build context: $ctx"
  git archive HEAD | tar -x -C "$ctx"
  read -r base revision < "$ctx/NONA_BASE"
  version="$base-nona.dev-$(git rev-parse --short HEAD)"
  printf '%s\n' "$version" > "$ctx/VERSION"
  docker buildx build --platform linux/amd64 --load -t "nonafox:$version" "$ctx"
  docker image inspect "nonafox:$version" --format '{{.Id}}'
)
```

## 6. 交给 AI 时可直接使用的任务说明

- **定制**：「先读 `AGENTS.md`、`NONAFOX.md`、`NONA_BASE`，确认当前官方基线。从指定 `nona-v…` 分支创建短分支，实现［需求］。按影响范围验证，汇报改动、测试和风险。不要升级基线或发布镜像。」
- **升级**：「将［旧定制线］升级到官方［准确 Tag］，在新版本分支保留旧定制提交，核实官方 SHA，更新 `NONA_BASE`。列出冲突和数据库兼容性结果，推送新线并检查 CI，保留旧线，不发布。」
- **发布**：「从［指定定制线］已通过 CI 的［提交 SHA］发布［完整定制 Tag］，核对远端和标签唯一性，等待镜像任务完成，回报完整镜像地址、Digest 和 Actions 链接，不部署。」

交接时记录：**官方 Tag + SHA、定制分支 + SHA、测试结果、未验证项**。发布过再附镜像 Tag 和 Digest。任何示例都不代表已发布的版本，也不构成推送或部署授权。
