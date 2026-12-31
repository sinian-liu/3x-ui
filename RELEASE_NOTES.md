## v3.13.5 更新内容

本版同步上游 MHSanaei/3x-ui v3.13.5。

### 上游修复与改进

- 修复 v3.13.0 的多处回归，包括 Nodes（节点）页面、Detach Clients（分离客户端）、Move Inbound（移动入站）和登录等问题。
- 改进 Nodes 主从一致性：主面板与节点之间的入站、客户端、流量计数和状态同步更可靠，节点重装、地址变更、证书固定等场景处理更稳妥。
- 修复路由规则中正则匹配输入的逗号被吞的问题。
- 修复订阅链接细节：TUIC 分享链接带上 zero_rtt_handshake；外部 WireGuard 链接转 Clash 时保留 reserved、MTU、keepalive 和 DNS；WireGuard 链接导入兼容未转义的密钥。
- VLESS Encryption 新增 0-RTT / 1-RTT 客户端模式选择。
- 订阅新增 Happ 代理 ping 模式设置。
- 修复 IP 证书指针文件在 uutils 版 mv 下的暂存问题；Xray 核心停机时仍可切换版本，面板被杀后残留的核心会被停掉。
- Telegram 机器人、流量 webhook、界面对话框与文档站等若干小修复。

### March 定制版保留内容

- 中文安装界面与中文 x-ui 菜单（含菜单底部推广信息）。
- 赞助位为 37VPS主机评测（https://www.1373737.xyz/），无第三方广告。
- 重新安装或更新时保留原面板路径、登录账密和端口；全新安装先询问路径、用户名和密码，回车跳过则随机生成；安装最后一屏显示登录信息，菜单可查看用户名和密码明文。
- 适配 onekey 脚本的非交互安装（不改 onekey 本身）。
- 安装、更新与发布均使用本仓库 sinian-liu/3x-ui。
