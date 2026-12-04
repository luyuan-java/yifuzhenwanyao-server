# 一符镇万妖 · 局外平台服（独立隔离目录 `yifu_platform/`）

> 本仓库为 `https://github.com/luyuan-cpp/xuanming-server-mmo` 的原生 Fork，保留 `upstream` 上游跟踪链路。
> **严守零上游冲突隔离原则**：所有《一符镇万妖》新增局外平台业务全部收口于独立目录 `yifu_platform/`，**零修改任何上游文件**。

## 为什么这套架构最合适？

1. **上游 Bug 低冲突同步**：上游 `luyuan-cpp/xuanming-server-mmo` 修复通用框架、安全或基础设施缺陷时，直接运行 `pwsh yifu_platform/scripts/sync_upstream.ps1`（`git fetch upstream main && git merge upstream/main`）即可零冲突跟进，并自动审计确保未改动上游目录任何文件。
2. **战斗服彻底解耦**：不依赖上游 MMORPG C++ Scene/Battle 节点；通过 HMAC-SHA256 票据与轻量化 HTTP 接口对接独立多人战斗服 `luyuan-java/yifuzhenwanyao-battle-server`（建房、入场/重连票据签发、幂等结算回调）。
3. **WebGL / 小游戏 / Unity `JsonUtility` 原生友好**：默认放行全局 CORS 预检（`OPTIONS 204`），所有客户端可见响应严格输出扁平结构体与强类型数组，无动态 `map[string]T`。
4. **良心商业化与反上班红线写进代码守门**：
   - `monetization.ValidateCatalog()` 在启动与单测强制拦截 `CombatBonus != 0`、`IsGacha == true` 或任何诱导捐赠/打赏/收款码文案；
   - `AntiWorkPolicy` 硬锁 `staminaCap = 0`、`dailyMandatoryQuests = 0`、`loginStreakPenalty = false`、`combatPowerLeaderboard = false`；
   - 按端分层：PC/主机（买断+DLC、零广告）、小游戏/网页（禁插屏、纯自愿激励默认首审关闭 + 一次性「永久免广告特权卡」免播领奖）、全平台（明码 0 数值外观直购 + 好友赠礼 + 永不过期游历通行证 + 开黑房全队共享主题皮肤视觉氛围）。

## 运行与测试

```powershell
cd yifu_platform
go test -v ./...

# 启动局外平台服（默认监听 :18081，自动对接 :18082 独立战斗服）
go run ./cmd/platform-server
```
