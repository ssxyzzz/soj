# <img src="web/public/favicon.svg" width="32" height="32" alt=""> SOJ 在线判题系统

**Ssxyz Online Judge** 是面向班级与编程社团的轻量级在线判题系统。老师可以把讲解、例题和练习编成一门课，按班布置作业或组织考试。学生可以在浏览器里写代码、自测、提交，再从错题本和知识星图回到需要练习的题目。

[快速启动](#快速启动) · [课堂与练习](#课堂与练习) · [课程与课件](#课程与课件) · [出题与判题](#出题与判题) · [部署与维护](#部署与维护) · [本地开发](#本地开发) · [路线图](#路线图)

| 场景 | 可以做什么 |
| --- | --- |
| 课堂教学 | 按章节发布 HTML 课件，分步演示或播放有声讲解，随堂打开画板和配套练习。 |
| 自主练习 | 按难度、知识点和标签找题，跟随题单练习，查看逐点评测、图文题解和视频解析。 |
| 作业考试 | 作业即时出分，班级考试支持 OI 赛制和赛后隐藏期，还可举办课堂 PK 和全站比赛。 |
| 教学管理 | 批量建号、分配角色、导入题包、查看成绩表、比对代码，按需启用 AI 助教。 |

SOJ 可用 Docker Compose 在单机部署，支持 **C11、C++14 和 Python 3**。仓库提供[四种题型的示例](#题型示例)，可以直接用于课堂演示。

## 快速启动

在 Linux 主机上准备 Bash、Make、curl、Docker 和支持 `!override` 的 Compose v2 插件。go-judge 沙箱需要特权容器和 cgroup 支持。

`make up` 会先运行代码检查，请提前安装 Go 和 Node.js（含 npm）。仓库使用 [Go 1.26.11](server/go.mod) 和 [Node.js 22.21.1](scripts/toolchain.sh)。

### 1. 只允许本机访问

[默认配置](docker-compose.yml)会将站点 `80`、MongoDB `27017` 和沙箱 `5050` 发布到宿主机的所有接口。首次试用时，在仓库根目录新建 `docker-compose.override.yml`，已有文件则合并相应配置。下面用 `!override` 替换原端口映射，将三个端口都绑定到本机。

```yaml
services:
  soj:
    ports: !override
      - "127.0.0.1:80:8080"
    environment:
      SOJ_TRUSTED_PROXIES: "none"
  mongo:
    ports: !override
      - "127.0.0.1:27017:27017"
  sandbox:
    ports: !override
      - "127.0.0.1:5050:5050"
```

### 2. 启动并检查服务

在仓库根目录检查合并结果。以下命令应显示三个 `host_ip`，值都为 `127.0.0.1`。如果 80 端口已被占用，修改站点映射中的 `80` 并相应调整访问地址。

```bash
docker compose config | grep 'host_ip:'
```

先启动数据库和沙箱，让依赖它们的测试也能运行，再构建并启动整站。

```bash
docker compose up -d --wait mongo sandbox
make up
make ps
curl -fsS --retry 5 --retry-connrefused \
  http://127.0.0.1/api/health
```

`make ps` 应列出正在运行的 `soj`、`judge`、`mongo`、`sandbox`。健康检查返回 HTTP 200，且 `data.db` 和 `data.sandbox` 均为 `true` 时，说明 Web 服务能连接数据库和沙箱。独立判题进程还要通过一次正式提交来验证。

### 3. 完成第一次提交

1. 打开 [本机站点](http://127.0.0.1/)。用户表为空时，系统会创建管理员 `root`，初始密码为 `sojroot123`。**首次登录后立即到「个人设置 → 安全设置」修改密码**，然后重新登录。
2. 新站首次启动会自动导入 [8 道种子题](data/seed/)。在「题库」打开 [Hello, SOJ!](data/seed/1_hello_soj/problem.md)，点击「提交」，选择 Python 3，粘贴并提交下面的代码。

```python
print("Hello, SOJ!")
```

在「我的提交」中看到 **AC（100 分）** 就完成了第一次评测。若一直显示 `Pending`，先运行 `docker compose logs --tail=80 judge`。只做「自测」会直接调用沙箱，既不经过判题队列，也不会留下提交记录。

## 课堂与练习

### 样例通过了，为什么只拿到 40 分？

用种子题 [Subtask A+B](data/seed/4_subtask/) 上一堂关于整数溢出的课。

1. **课前**　创建班级并发放邀请码。学生还没有账号时，管理员可以先导入花名册批量建号。将这道题加入班级作业，先让学生用 C++ 的 `int` 读入、相加并输出。
2. **课中**　从成绩表查看各人的得分，打开[子任务配置](data/seed/4_subtask/data/config.yaml)。前两个测试点都通过才得 40 分，第三个占 60 分。让学生预测 [20 亿加 20 亿](data/seed/4_subtask/data/test3.in) 的结果，再讨论为什么 32 位有符号整数存不下这个和。
3. **课后**　让学生把两个操作数都改为 `long long`，重新提交，比较两次得分。把相关题目编成分章题单，学生可以按进度继续练习，或在知识星图里筛选同一知识点下尚未解决的题目。

### 学生如何练习

- **写代码**　在题面可以直接提交代码。解锁「在线编程」后，可以在分栏工作台里编写、格式化代码并运行多组自测。填写期望输出后，工作台会自动比对结果。草稿保存在当前标签页，按题目和练习场景区分，同题切换语言共用一份草稿。在公共电脑上使用后，请退出登录以清理草稿。
- **查错与交流**　从提交详情查看各测试点结果。页脚的「代码对比」支持双栏比较和过滤注释。全站、题目和比赛各有讨论区，发帖与回复受角色权限控制。站内通知会提醒作业和赛事安排。
- **回顾进度**　个人主页显示难度分布、首次通过记录、连续通过天数、连击和近期提交。「已解决」按可见题目去重，AC 率按提交次数计算。知识星图按知识点统计，通过 3、6、10 题分别达到「点亮」「熟练」「掌握」。还可查看成就条件、佩戴勋章和管理收藏。

<details>
<summary>教师如何查看成绩、复核代码和使用 AI 助教</summary>

- 作业区分「已提交」与「已满分」。考试和比赛可以锁题、隐藏难度与知识点，隐藏成绩期间只显示提交情况。班级考试成绩公开后，学生可回到原题练习，后续提交不会改变考试成绩。
- 在作业、考试或比赛的管理区运行「代码查重」，可查看同题提交的相似片段及风格变化。扫描在站内完成。相似度和 AI 代写线索仅供人工复核，取消或恢复成绩需要独立权限。
- 在「管理后台 → AI 助教」配置服务后，可启用分级提示、找 bug 和作业或考试总结。有提交明细权限的老师可从作业或已公开的考试成绩表进入未通过的提交，发起「找 bug」。由发起人消耗站内货币或次数，提交者可以免费查看最新分析。

</details>

## 课程与课件

默认在主导航的「题库」和「题单」之间显示「课程」。在「管理后台 → 系统设置 → 基础」关闭「显示课程导航」并保存后，所有人（包括管理员和访客）的桌面顶栏和手机菜单都会隐藏该入口。已有课程链接和访问权限保持不变。

登录后从「课程」进入章节目录。课程管理员持有 `course.manage`，可以管理全站课程、下载原件和发布课件。该权限默认仅 `root` 持有，建议只授予可信任的课件作者。

1. 点击「新建课程」，填写简介、设置 D1–D10 难度范围并添加章节。章节可以跟随课程难度，也可以单独指定一档。
2. 在章节中点击「导入课时」。每次提交一份 UTF-8 独立 HTML（最多 12 MiB）或一个单课时 ZIP（最多 5 MiB）。预览并核对知识点与练习后，点击「保存课时与课程」，目录修改也会一并保存。
3. 草稿仅课程管理员可见。点击「发布课程」后，所有登录用户都能学习。已发布课程的修改保存后立即生效。替换课件前可下载原件，替换时保留课时链接和已有的关联。

**普通课件**可全屏播放，用左右方向键翻页，用空格或 PageDown 执行下一步，步骤结束后翻页。「复制本页链接」可以分享指定页面，重新打开时从该页的第一步开始。

**有声课件**使用内含配音和讲解步骤的单文件 HTML。若使用独立的 `$soj-narrated-course` 制作工具，可在编辑页点击「复制 Agent 制作要求」，带上课程简介、难度和章节信息。多知识点工作坊可在例题分析、逐行板书与运行对照之间跳转。按空格播放或暂停，按左右方向键切换讲解步骤。

浏览器按账号保留最近 100 个未播完的课时位置。「继续学习」可从上次的位置接着听，「复制当前进度链接」可分享播放时间。接收者仍需有访问权限。进度只保存在本机，预览不记录，课件内容改变后旧进度失效。

<details>
<summary>制作多页 ZIP 课件与分步演示</summary>

一个 ZIP 包含 1–60 页 HTML，最多 180 个条目。解压后和资源内联后的总大小各不超过 8 MiB。默认按 HTML 文件路径的字典序播放。也可以在包内根目录放置 `lesson.yaml` 指定顺序和页面 ID。

下面的清单把两页讲解关联到新站的第 4 题。将清单和对应的 `pages/01.html`、`pages/02.html` 一起打包，已有题库请替换为实际题号。

```yaml
version: 1
title: A+B 为什么只得了 40 分
tags: [基础语法]
problems: [4]
pages:
  - id: add
    title: 两个整数相加
    file: pages/01.html
  - id: overflow
    title: 结果超出范围
    file: pages/02.html
```

- 页面 ID 必须唯一，可用 1–48 位英文字母、数字、下划线或短横线。更新时沿用 ID，旧链接仍能定位到原页。每课时最多关联 12 个知识点、20 道练习，练习按题目可见性和赛事锁题规则展示。
- 用相对路径引用随包提供的图片、字体、CSS 和普通 JS。请事先打包模块依赖，避免外链、动态加载、嵌套网页和 CSS `@import`。
- 课件可通过 `window.SOJ` 调用 `next()`、`prev()` 和 `go(id)`。用 `window.SOJ.onStep(fn)` 注册回调，执行了一步就返回 `true`，可以翻页时返回 `false`。主题变化会更新根元素的 `data-theme`，并触发 `soj:theme`。
- 课件在只允许执行脚本的沙箱 iframe 内播放。发布前请审核 HTML 与脚本，学生可以读取课件源码。请勿写入保密试题、隐藏答案或凭据。课件内的交互不计入正式成绩。

</details>

## 出题与判题

**网页建题**适合单题录入。用 Markdown 和 KaTeX 编写题面与样例，可粘贴图片、上传附件，备题时可勾选「隐藏」。建题或编辑页上传的 ZIP 用于测试数据和配置，包含完整题面的题包请走「题库 → 导入题目」。

**批量导入**支持 SOJ 和 Hydro 题包，单题或多题 ZIP 均可。默认自动分配题号。导入 SOJ 包时，开启「已存在题号跳过」会读取 `题号_标题` 或 `题号 标题` 中的题号，已占用的题号直接跳过。导入 Hydro 包时选择「从 Hydro 导入」，保留原有的 `problem_zh.md` 和 `testdata/` 结构即可。

**种子题**仅在新站首次启动时自动导入。之后在 `data/seed/` 新增目录时，可从后台「题库维护」重新部署种子题，或直接通过导入页添加。

### 题型示例

点击题型可打开对应的示例题包。英文标识是 `problem.yaml` 中的 `type` 值。

| 题型 | 作答与评测 |
| --- | --- |
| [传统题](data/seed/1_hello_soj/) `default` | C11、C++14 或 Python 3，支持标准输入输出、文件读写、[子任务计分](data/seed/4_subtask/)和自定义校验器。 |
| [客观题](data/seed/6_objective/) `objective` | 单选、多选、判断和填空可组合成卷，提交即判，满分后解锁解析。 |
| [函数题](data/seed/7_function_add/) `function` | 学生补全 C++ 函数，系统将实现与驱动程序合并编译。 |
| [交互题](data/seed/8_interactive_guess/) `interactive` | 学生用 C 或 C++ 作答，程序通过双向管道与交互器通信。 |

<details>
<summary>SOJ 题包目录、文件读写和自定义校验器</summary>

一个目录对应一道题。可从已有题目的「下载数据」获取模板。以传统题为例，题面和样例写在 `problem.md`，数据按同名输入和答案配对。

```text
4_subtask/
├── problem.md
├── problem.yaml      # 标题、题型、难度等
└── data/
    ├── config.yaml   # 时限、内存和子任务
    ├── test1.in
    ├── test1.out     # 也可用 test1.ans
    ├── test2.in
    ├── test2.out
    ├── test3.in
    └── test3.out
```

- 客观题在 `problem.yaml` 的 `questions` 中写小题，用 `answer.yaml` 存答案、`answer.md` 存解析。函数题在 `data/` 中放 `driver.cpp` 和 `template.cpp`，交互题放 `interactor.cpp`。
- 默认逐行比对，忽略行尾空格、制表符、回车和文末空行。宽容模式按空白分词，可设置浮点误差。子任务组内的测试点全部通过才获得该组分数。
- 文件读写模式只评判指定输出文件的内容。输出通过管道收集，应按顺序写入，不能依赖随机定位、回读或重新打开截断。
- 自定义校验器（SPJ）可在 `data/config.yaml` 中声明 `checker: checker.cpp`。沙箱内置 [testlib.h](deploy/sandbox/testlib.h)，调用顺序为 `checker 输入文件 选手输出 标准答案`。退出码 0 表示通过。校验器返回 3、崩溃或资源超限时，判为系统错误。其余非零退出码判为不通过。暂不支持 `quitp` 部分分。

</details>

## 部署与维护

### 运行架构

SOJ 按单站点设计。[前端](web/src/)使用 Vue 3、TypeScript、Pinia 和 Element Plus。Vite 生成的静态文件嵌入 [Go 程序](server/cmd/soj/main.go)，由 Gin 提供页面和 API。

Compose 用同一个程序启动两个进程。`soj` 处理 Web 请求和自测，`judge` 以 `--judge-only` 模式领取编程题提交。两者共用测试数据卷和 MongoDB 7 单节点副本集。

```text
自测  soj → sandbox
提交  soj → mongo → judge → sandbox
```

新提交优先于批量重测。前端通过 SSE 更新评测进度，连接中断时可退回轮询。`/api/health` 返回 503 时，查看 `data.db` 和 `data.sandbox`，再通过 `make logs` 定位故障。沙箱恢复后，可按题目或场次重测受影响的提交。

### 上线前检查

- **访问入口**　保留站点的本机绑定，通过 HTTPS 反向代理对外提供服务。参考 [Caddy 部署说明](deploy/https/README.md)，将上游端口与站点映射对齐。服务器无需从宿主机访问数据库或沙箱时，可在覆盖文件里分别将它们的 `ports` 设为 `!override []`。
- **代理与登录**　`SOJ_TRUSTED_PROXIES` 只填写服务实际信任的代理 IP 或 CIDR，直连时用 `none`。`SOJ_JWT_SECRET` 留空时首次启动会生成随机密钥并写入密钥卷。请勿将密钥和本机部署配置提交到仓库。
- **账号与授权**　修改初始密码并检查注册设置。由 `root` 在「管理后台 → 角色与权限」创建角色。网页建题、批量导入、课程管理、成绩明细、重测、备份与密钥管理均可分别授权，完整列表见[权限定义](server/internal/repo/perm.go)。
- **升级与回退**　项目不保证历史版本兼容。升级前保留当前版本与可用备份，先在独立环境验证恢复流程。升级时间请避开课堂、比赛和考试。

<details>
<summary>配置变量、内存预算与输出上限</summary>

[服务配置](server/internal/config/config.go)从环境变量读取。Compose 部署时，`.env` 只会为 [Compose 文件](docker-compose.yml) 中引用的变量提供替换值。可参照 [.env.example](.env.example) 设置 `SOJ_JWT_SECRET`、`SOJ_SANDBOX_MEM_LIMIT` 和 `SOJ_SANDBOX_MEM_RESERVE`。代理和判题并发等固定值要在覆盖文件中修改对应服务的 `environment`。

- `SOJ_MONGO_URI`、`SOJ_MONGO_DB`、`SOJ_DATA_DIR` 和 `SOJ_SANDBOX_ADDR` 分别指定数据库连接、库名、测试数据目录与沙箱地址。Web 和判题进程应指向同一组资源。
- `SOJ_JUDGE_WORKERS` 在 `soj` 中为 0，在 `judge` 中默认为 2。增加并发不会扩大沙箱的共享内存预算。
- 新提交排队上限为每个账号 10 份、全站 500 份。达到上限时返回 HTTP 429，请等候已有提交完成后重试。
- 沙箱默认上限 `8g`，预留 `1g`，剩余 7 GiB 由编译、正式评测和自测共享。还需为宿主机及其他容器留出内存。编译单次申请 1 GiB，交互题要同时为选手和交互器申请额度。
- 运行时栈上限等于题目内存限制，栈、堆和静态区共用额度。每个测试点的标准输出与文件答案各限 256 MiB，标准错误限 1 MiB，超限判 OLE。自测页面只展示前 64 KiB 标准输出，截断后跳过期望比对。
- 每路大输出另预留 256 MiB 调度额度。限 128 MiB 的题在标准模式下申请 384 MiB，文件模式下申请 640 MiB，选手程序本身仍限 128 MiB。
- 修改沙箱内存后，等评测结束，再运行 `docker compose up -d soj judge sandbox` 让三个服务同步加载配置。重建沙箱会短暂中断评测。

</details>

### 备份与恢复

`make backup` 将 MongoDB、测试数据和上传文件打包为 age 加密归档，容器保留一份，宿主机副本放在 `backups/`。需要分别安排数据库和文件备份时，可用 [备份脚本](scripts/backup.sh) 的 `--tier db` 和 `--tier media`。

**归档不含私钥。** 默认由服务器密钥卷保管私钥，恢复时用 `--pull-key`。启用离线私钥会更换密钥并删除服务器上的旧私钥。切换前先保管好旧归档对应的私钥，切换后保存仅展示一次的新私钥并重新全量备份。

以下命令只校验归档，先把 `ARCHIVE` 改成实际路径。离线模式将 `--pull-key` 替换为对应的私钥文件路径。

```bash
ARCHIVE=backups/待校验的归档.tar.age
./scripts/restore.sh "$ARCHIVE" \
  --pull-key --verify
```

**正式恢复会覆盖归档中对应的数据库集合和文件。** 先停止写入，核对目标环境与备份，再移除 `--verify` 并按[恢复脚本](scripts/restore.sh)提示确认。日常可用 [磁盘巡检脚本](scripts/disk-patrol.sh) 检查空间占用。

## 本地开发

以下命令都从仓库根目录执行。

**只改前端**时，可以复用快速启动中已运行的 Compose 站点。把代理目标指向站点的实际端口。

```bash
SOJ_API_TARGET=http://127.0.0.1:80 \
make web-dev
```

**同时开发前后端**时，保留[本机端口映射](#快速启动)，只需用容器运行 MongoDB 和沙箱。Go 进程使用单独的 `soj_dev` 开发库和 `server/data/` 下的数据目录。`directConnection=true` 让宿主机直接连接副本集节点。

```bash
# 终端一
docker compose up -d --wait mongo sandbox
SOJ_ADDR=127.0.0.1:8080 \
SOJ_MONGO_URI='mongodb://127.0.0.1:27017/?directConnection=true' \
SOJ_MONGO_DB=soj_dev \
SOJ_SEED_DIR="$PWD/data/seed" \
make soj-dev
```

```bash
# 终端二
make web-dev
```

访问 [Vite 开发页](http://127.0.0.1:5173/)。`/api` 默认代理到 `127.0.0.1:8080`。本机 Go 进程默认也处理判题。Vite 开发服务器会监听所有网络接口，请在可信的开发网络中使用。

`make import DIR=绝对路径` 可导入单个 SOJ 题目目录，运行时要传入与开发服务相同的数据库连接、库名和数据目录。Compose 站点建议从网页导入，确保题目数据写入共享卷。

### 检查与构建

| 命令 | 用途 |
| --- | --- |
| `make check` | 检查前端依赖，执行 ESLint、Stylelint、Go vet、后端性能检查、Go 测试和 vue-tsc。已安装 staticcheck 时一并运行。 |
| `(cd web && npm run build)` | 单独验证 Vite 生产构建。与 `make check` 合用可覆盖 [CI](.github/workflows/ci.yml) 的检查和构建步骤。 |
| `make bin` | 开发调试。跳过检查，编译前后端，热替换并重启运行中的 `soj`。独立的 `judge` 保持原版本。 |
| `make up` | 完整检查与构建，更新 `soj`、`judge` 镜像并应用 Compose 配置。 |
| `make ps` / `make logs` / `make down` | 查看状态、跟踪日志、停止并移除容器。`make down` 保留数据卷。 |

依赖 MongoDB 的 Go 仓储测试使用独立测试库，本机 MongoDB 不可达时会跳过。沙箱集成测试也依赖本机沙箱。手工验证通过本机 HTTP API 进行，避免直接修改站点数据库。

修改[沙箱镜像](deploy/sandbox/Dockerfile)中的编译器或 `testlib.h` 后，请单独重建沙箱。

```bash
docker compose build sandbox
docker compose up -d sandbox
```

## 路线图

- **近期更新**　v0.105 系列改进了题单、班级、赛事和在线编程。
- **课程与个人主页**　v0.106 引入交互式课程，v0.107 更新个人主页与知识星图，v0.108 增加有声课件、分环节讲解和本机续播。[v0.108.1](web/src/utils/version.ts) 支持全站统一显示或隐藏课程导航。
- **后续候选**　比赛封榜与揭榜、复用历史比赛配置、结构化题面编辑和校验器部分分。具体范围与时间尚未确定。

## 许可证

SOJ 以 [GNU AGPL-3.0](LICENSE) 开源。随项目分发的第三方组件遵循各自的许可证。
