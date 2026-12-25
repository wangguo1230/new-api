---
name: prod-deploy
description: >-
  Deploy, release, restart, roll back and inspect the production new-api cluster on
  the three servers 38.58.181.2 / 38.46.222.186 / 38.147.105.188 (SSH port 10222,
  user root). Use whenever the user asks to 发布 / 部署 / 上线 / 发版 / 重启线上 /
  回滚 / 摘流 / 查看线上容器、镜像、日志 / 核对线上版本. Every connection MUST go
  through the local SOCKS5 proxy 127.0.0.1:7071 via scripts/socks5_proxy.py used
  as an OpenSSH ProxyCommand; direct connections are not allowed. Covers the
  cluster topology, OpenResty drain/restore steps, rolling release flow with
  digest-pinned images, rollback scripts and read-only health checks.
---

# 线上 new-api 集群部署（prod-deploy）

## 触发条件

用户提到以下任意场景时先加载本技能：

- 发布 / 部署 / 上线 / 发版 / 更新线上版本 / 重启线上服务
- 回滚线上版本、线上容器异常需要摘流
- 查看线上容器、镜像、日志、健康状态，核对线上跑的是哪个提交
- 提到三台服务器 IP（`38.58.181.2` / `38.46.222.186` / `38.147.105.188`）

## 硬性约定

1. **必须走本地 SOCKS5 代理**：`127.0.0.1:7071`（端口以用户最新说明为准）。不要直连、不要用浏览器。
2. **SSH 端口统一 10222，账号 root**；密码由用户提供，**不要写进仓库、技能文件或任何代码**，回复里也不要贴完整密码。
3. **默认只读**：查状态、看日志、核对版本可以直接做；**拉镜像、改 compose、重启容器、改 OpenResty 配置、回滚都属于高危写操作，先说明要做什么、影响哪一台，等用户确认后再执行**。
4. **一次只动一台**，确认健康后再动下一台。
5. **不要动无关容器**：B 上的 `new-api-standalone` 是独立实例，不属于集群；A 上的 sub2api / epusdt / transithub、B 和 C 上的 gpt-pro / codex-team / recharge 等都不是部署对象。
6. **不要删旧镜像、不要 `docker system prune`**：旧镜像是回滚兜底。
7. **不要碰发布目录里的 `before.dump.age`**：这是发布前的加密数据库备份，只读不动。
8. **不要打印环境变量明文**：`SQL_DSN`、`REDIS_CONN_STRING`、`SESSION_SECRET`、`CRYPTO_SECRET` 等一律不回显、不落盘。

## 连接方式（本机已验证可用）

本机 Windows 的 OpenSSH 不支持 SOCKS5，也没有 `nc` / `connect` / `plink`，所以用本技能自带的
`scripts/socks5_proxy.py`（纯 Python 标准库）充当 `ProxyCommand`。

```powershell
$py    = "C:\Users\60297\AppData\Local\Programs\Python\Python312\python.exe"
$relay = "D:\MyWorkspace-idea\songsong\new-api\.agents\skills\prod-deploy\scripts\socks5_proxy.py"
$env:SOCKS5_PROXY = "127.0.0.1:7071"   # 端口变了改这里

# 1) 交互式登录（手动输入密码）
ssh -p 10222 -o "ProxyCommand=$py $relay %h %p" root@38.58.181.2

# 2) 一次性执行命令（命令里不要带双引号）
ssh -p 10222 -o "ProxyCommand=$py $relay %h %p" root@38.58.181.2 "hostname; uptime"

# 3) 执行本地脚本（推荐：避免引号被吃掉、CRLF 报错）
(Get-Content D:\path\check.sh -Raw) -replace "`r","" |
  ssh -p 10222 -o "ProxyCommand=$py $relay %h %p" root@38.58.181.2 "tr -d '\r' | bash -s"

# 4) 传文件
scp -P 10222 -o "ProxyCommand=$py $relay %h %p" .\file.txt root@38.58.181.2:/tmp/
```

非交互执行（需要自动跑脚本时）用 askpass，脚本本身不含密码，只回显环境变量：

```powershell
# 一次性准备：C:\Users\60297\AppData\Local\Temp\prod_askpass.cmd 内容为
#   @echo off
#   echo %PROD_SSH_PASS%
$env:PROD_SSH_PASS = "<用户提供的密码>"
$env:SSH_ASKPASS   = "C:\Users\60297\AppData\Local\Temp\prod_askpass.cmd"
$env:SSH_ASKPASS_REQUIRE = "force"
# 跑完记得清掉：Remove-Item Env:PROD_SSH_PASS
```

连不上时按这个顺序排错：

| 现象 | 原因 / 处理 |
| --- | --- |
| `ProxyCommand` 失败、`kex_exchange_identification` | 代理没开或端口变了。先验代理：`curl.exe -s -m 10 --socks5-hostname 127.0.0.1:7071 https://api.ipify.org` |
| `bash: line N: $'\r': command not found` | Windows 换行符。用 `-replace "`r",""` 或远端 `tr -d '\r'` |
| `xxx: command not found`（命令里有双引号） | PowerShell 会吃掉引号。改成脚本管道执行 |
| 卡在密码提示 | 交互式输入密码，或用上面的 askpass；不要加 `-o BatchMode=yes` |
| 主机指纹报错 | 确认 IP / 端口没变后 `ssh-keygen -R "[38.58.181.2]:10222"` |

## 机器清单与拓扑

| 代号 | 公网 IP | 主机名 | 系统 | 角色 | new-api 容器 | compose 目录 | compose 服务名 | 监听 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 38.58.181.2 | f7x-0307 | Ubuntu 24.04 | **流量入口**（OpenResty + 本机 new-api） | `new-api` | `/data/1panel/1panel/docker/compose/new-api` | `new-api` | `127.0.0.1:3000` |
| B | 38.46.222.186 | f7x-0136 | Ubuntu 24.04 | 集群节点 | `new-api-cluster-node` | `/data/new-api-cluster-node` | `new-api-cluster-node` | `10.77.0.2:13000` |
| C | 38.147.105.188 | zenolenta | Debian 13 | 集群节点 | `new-api-worker-2` | `/data/new-api-cluster-worker-2` | `new-api-worker-2` | `10.77.1.2:13000` |

- 三台之间用 WireGuard（`wg0`，UDP 51820）互通：A = `10.77.0.1`（中心），B = `10.77.0.2`，C = `10.77.1.2`。
- 每台的 new-api 都是 **Docker Compose** 起的，`restart: always`，健康检查是 `wget http://127.0.0.1:3000/api/status` 里含 `"success": true`。
- B、C 的 compose 用 `env_file: .env`，**不要改 `.env`**。
- A 的 compose 在 1Panel 目录下，历史上发布就是直接改这个文件；如在 1Panel 面板操作，注意别把文件覆盖回旧镜像。
- 镜像统一用 digest 固定：`ghcr.io/wangguo1230/new-api@sha256:<digest>`，镜像标签带 `org.opencontainers.image.revision`（= git 提交）。

### 当前线上版本（2026-12-22 核实，会变，用前重新确认）

- 三台一致：`ghcr.io/wangguo1230/new-api@sha256:0ede9719954fbd6e80f5958a951f131abed36eaa3dd4ae10310621c402fc6ab8`
- revision：`c90747b084d306071134016361d9b9fd7263f59e`（本地 `c90747b08 Merge branch 'new-ui-pelican' into feat/image-tier-billing`）

## 流量入口与摘流 / 恢复（只在 A 上操作）

线上域名 `songsongai.com` 和 `ai.songsongai.com` 的入口是 **A 上的 OpenResty 容器**（名字可能是 `1Panel-openresty-xxxx`，用 `docker ps --filter name=openresty` 查）。

站点配置在宿主机：`/data/1panel/1panel/www/sites/<域名>/{proxy,upstream}/`

三个 upstream 里都列了三台节点，`least_conn`，权重 **A=3 / B=4 / C=8**：

- `songsongai.com/upstream/new_api_relay_main.conf` → `new_api_relay_main`
- `ai.songsongai.com/upstream/new_api_relay_ai.conf` → `new_api_relay_ai` 和 `new_api_relay_gemini`

另外有两处**直连本机 3000**（不走 upstream）：

- `songsongai.com/proxy/root.conf`：`proxy_pass http://127.0.0.1:3000`
- `ai.songsongai.com/proxy/api.conf`：`proxy_pass http://127.0.0.1:3000`

摘流做法（参考上次发布留在 `/data/new-api-releases/*/drain-*/` 里的 `.orig` / `.drain` 文件）：

- **摘 A**：三个 upstream 里 `server 127.0.0.1:3000 ...` 行尾加 ` down`，并把上面两处直连 `proxy_pass` 改成另一台节点（上次用的是 `http://10.77.0.2:13000`）。
- **摘 B / C**：在三个 upstream 里把对应 `server 10.77.x.2:13000 ...` 行尾加 ` down` 即可。
- **别漏 `new_api_relay_gemini`**：上次发布的 drain 目录里没有它，漏了的话 v1beta 流量还会打到待发布节点。
- 改完必须先测再重载：

```bash
OC=$(docker ps --filter name=openresty --format '{{.Names}}' | head -1)
docker exec "$OC" nginx -t && docker exec "$OC" nginx -s reload
```

- 恢复：把配置改回原样（`.orig` 是原始文件），同样 `nginx -t` + `reload`。

## 标准发布流程（滚动，一次一台，上次顺序 A → B → C）

0. **预检（只读）**
   - 拿到目标镜像 digest（CI 推到 `ghcr.io/wangguo1230/new-api`），确认三台都能拉到。
   - 记录三台当前 digest、revision、健康状态；对照本地 git 提交，确认要发什么。
1. **建发布目录**（沿用历史约定，方便回滚和追溯）
   `/data/new-api-releases/<YYYYMMDD>-<A|B|C>.<8位随机>/<A|B|C>/`，里面存：
   `docker-compose.yml.before`、`service`（compose 服务名）、`workdir`（compose 目录）。
2. **摘流**：按上一节在 A 上把该节点摘掉，`nginx -t` + `reload`。
3. **拉镜像**：`docker pull ghcr.io/wangguo1230/new-api@sha256:<新digest>`（报未授权说明宿主机没 `docker login ghcr.io`，先问用户）。
4. **改 compose**：把 `image:` 行换成新 digest，另存一份 `docker-compose.yml.next`。
5. **起新容器**：
   ```bash
   cd "$(cat <发布目录>/<代号>/workdir)"
   docker compose up -d --no-deps --pull never --wait --wait-timeout 120 "$(cat <发布目录>/<代号>/service)"
   ```
6. **验证**（本机接口 + 容器健康 + 日志）：
   ```bash
   docker ps --filter name=new-api --format '{{.Names}} | {{.Image}} | {{.Status}}'
   docker inspect -f '{{.State.Health.Status}} {{.State.StartedAt}}' <容器名>
   docker logs --tail 200 <容器名>
   curl -s -m 5 http://127.0.0.1:3000/api/status      # A
   curl -s -m 5 http://10.77.0.2:13000/api/status     # B
   curl -s -m 5 http://10.77.1.2:13000/api/status     # C
   ```
7. **恢复流量**：配置改回原样，`nginx -t` + `reload`；再按 `prod-access` 技能走代理验证 `https://songsongai.com/api/status`。
8. **下一台**重复 2–7；全部完成后确认三台 digest 一致。
9. **任何一步异常立刻回滚**，不要继续往下发。

## 回滚

发布目录里自带 `rollback.sh`（会先比对 compose 是否又被改过，再还原旧 compose 并重建）：

```bash
bash /data/new-api-releases/<发布日期>-<代号>.<随机>/<代号>/rollback.sh
```

手动回滚等价于：还原 `docker-compose.yml.before` → `docker compose up -d --no-deps --pull never --wait --wait-timeout 120 <service>` → 恢复 OpenResty 流量。

## 常用巡检命令（只读，三台通用）

```bash
# 容器与镜像
docker ps --filter name=new-api --format '{{.Names}} | {{.Image}} | {{.Ports}} | {{.Status}}'
docker inspect -f 'image_id={{.Image}} started={{.State.StartedAt}} health={{.State.Health.Status}}' <容器名>
docker image inspect <image_id> -f '{{index .Config.Labels "org.opencontainers.image.revision"}}'
docker image inspect <image_id> -f 'repoDigests={{range .RepoDigests}}{{.}} {{end}}'

# 日志（应用日志也落在 <compose目录>/logs）
docker logs --tail 200 <容器名>

# 资源
docker stats --no-stream <容器名>
df -h / ; free -m ; nproc

# WireGuard 连通（A 上看三台握手）
wg show
```

线上业务接口排查（渠道、鹈鹕、对账等）不在本技能范围，用 `prod-access` / `prod-money` 技能走代理调接口。

## 风险提醒

- 摘流窗口内该节点不接流量，**必须先确认另外两台健康**再摘。
- C 的权重最高（8），摘 C 后压力会明显压到 A、B，注意观察。
- 改 OpenResty 配置前先备份原文件（`.orig`），改完必须 `nginx -t` 通过再 reload；`nginx -t` 失败就不要 reload。
- 发布前不要在宿主机上跑 `docker system prune`、不要删旧镜像。
- 三台的数据库 / Redis 由各自容器提供（A 上还有 `new-api-pg-wg`、`new-api-redis-wg`、`new-api-wg-proxy` 三个 systemd 服务做代理），发版期间不要重启它们。
