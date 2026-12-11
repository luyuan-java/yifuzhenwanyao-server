package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/httpapi"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/monetization"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/service"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/ticket"
)

func TestZeroP2WAndComplianceCatalogGuardrails(t *testing.T) {
	items := monetization.DefaultCatalog()
	tiers := monetization.DefaultTravelPassTiers()
	if err := monetization.ValidateCatalog(items, tiers); err != nil {
		t.Fatalf("default catalog failed compliance validation: %v", err)
	}
	for _, b := range monetization.DefaultTravelPassBooks() {
		if err := monetization.ValidateCatalog(items, b.Tiers); err != nil {
			t.Fatalf("travel pass book %s failed compliance validation: %v", b.PassID, err)
		}
	}
	bad := append([]monetization.CatalogItem(nil), items...)
	bad[0].CombatBonus = 1
	if err := monetization.ValidateCatalog(bad, tiers); err == nil {
		t.Fatalf("expected error when catalog item has non-zero combatBonus")
	}
	gacha := append([]monetization.CatalogItem(nil), items...)
	gacha[0].IsGacha = true
	if err := monetization.ValidateCatalog(gacha, tiers); err == nil {
		t.Fatalf("expected error when catalog item enables gacha")
	}
	badCopy := append([]monetization.CatalogItem(nil), items...)
	badCopy[0].Description = "请点广告支持作者，扫描收款码捐赠"
	if err := monetization.ValidateCatalog(badCopy, tiers); err == nil {
		t.Fatalf("expected error when description contains store-rejection wording")
	}
}

func TestPlatformEndToEndMonetizationTeamShareAndSettlement(t *testing.T) {
	secret := "platform-test-secret"
	battleMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer battleMock.Close()

	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleMock.URL,
		BattleWSBaseURL:       "wss://battle.example.test",
		PlatformPublicBaseURL: "https://platform.example.test",
		SharedSecret:          secret,
		RewardedAdSlotEnabled: false, // 首审默认关闭激励视频
	})
	if err != nil {
		t.Fatalf("init platform service: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, secret, "*").Handler())
	defer ts.Close()

	// 1. CORS 预检放行（WebGL / 小游戏硬要求）
	optReq, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/v1/auth/login", nil)
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil || optResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected CORS 204 preflight, got err=%v resp=%v", err, optResp)
	}
	_ = optResp.Body.Close()

	// 2. Steam PC 玩家与微信小游戏玩家登录，核验按端分层商业化策略与反上班红线
	steamLogin := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "steam", DeviceID: "steam_host_01", Nickname: "青云房主",
	})
	if !steamLogin.MonetizationPolicy.BuyToPlayBase || steamLogin.MonetizationPolicy.InterstitialAdsAllowed || steamLogin.MonetizationPolicy.RewardedAdSlotEnabled {
		t.Fatalf("unexpected steam policy: %+v", steamLogin.MonetizationPolicy)
	}
	if steamLogin.AntiWorkPolicy.StaminaCap != 0 || steamLogin.AntiWorkPolicy.DailyMandatoryQuests != 0 || !steamLogin.AntiWorkPolicy.ZeroPayToWinEnforced {
		t.Fatalf("anti-work policy violated: %+v", steamLogin.AntiWorkPolicy)
	}

	wxLogin := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "wechat_minigame", DeviceID: "wx_ally_02", Nickname: "清荷队友",
	})
	if wxLogin.MonetizationPolicy.Tier != monetization.TierMiniGame || wxLogin.MonetizationPolicy.InterstitialAdsAllowed || !wxLogin.MonetizationPolicy.PermanentAdFreeCardAvail {
		t.Fatalf("unexpected wechat policy: %+v", wxLogin.MonetizationPolicy)
	}

	// 3. 微信玩家在首审广告关闭下买断“永久免广告特权卡”，验证可直接跳过播放领取招财灵币
	adFreeBuy := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: wxLogin.Profile.PlayerID, ItemID: "perm_ad_free_card", PayWithCoins: false,
	})
	if adFreeBuy.CombatBonusGranted != 0 || !adFreeBuy.Profile.HasPermanentAdFree {
		t.Fatalf("ad-free card purchase invalid: %+v", adFreeBuy)
	}
	adClaim := postJSON[domain.ClaimRewardedAdResponse](t, ts.URL+"/api/v1/ads/rewarded/claim", domain.ClaimRewardedAdRequest{
		PlayerID: wxLogin.Profile.PlayerID, PlatformID: "wechat_minigame", SlotID: "post_match_bonus", UserInitiated: true,
	})
	if !adClaim.Ok || !adClaim.SkippedViaAdFree || adClaim.CombatBonusGranted != 0 {
		t.Fatalf("permanent ad-free bypass failed: %+v", adClaim)
	}

	// 4. 房主购入春节招财庭院主题 + 永不过期战令，验证开黑房全队视觉共享（0 数值）
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: steamLogin.Profile.PlayerID, ItemID: "theme_spring_golden_courtyard", PayWithCoins: false,
	})
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: steamLogin.Profile.PlayerID, ItemID: "travel_pass_spring_v1", PayWithCoins: false,
	})

	roomResp := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: steamLogin.Profile.PlayerID, Mode: "coop", MaxPlayers: 5, HeroID: "hero_daotong",
		Affixes: []string{"affix_festive_bounty"},
	})
	if roomResp.Room.MaxPlayers != 5 {
		t.Fatalf("expected maxPlayers=5, got %d", roomResp.Room.MaxPlayers)
	}
	joinResp := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/join", domain.JoinRoomRequest{
		PlayerID: wxLogin.Profile.PlayerID, RoomCode: roomResp.Room.RoomCode, HeroID: "hero_lingyi",
	})
	if joinResp.Room.SharedRoomThemeID != "theme_spring_golden_courtyard" || joinResp.Room.SharedByPlayerID != steamLogin.Profile.PlayerID || joinResp.Room.SharedThemeCombatBonus != 0 {
		t.Fatalf("expected team shared theme with 0 combat bonus: %+v", joinResp.Room)
	}

	// 5. 开局建房并核验票据 + 重连票据
	startResp := postJSON[domain.StartRoomResponse](t, ts.URL+"/api/v1/rooms/start", domain.StartRoomRequest{
		PlayerID: steamLogin.Profile.PlayerID, RoomID: roomResp.Room.RoomID,
	})
	if !startResp.Ok || len(startResp.PlayerGrants) != 2 {
		t.Fatalf("expected 2 player battle grants, got %+v", startResp)
	}
	reResp := postJSON[domain.ReconnectTicketResponse](t, ts.URL+"/api/v1/rooms/reconnect-ticket", domain.ReconnectTicketRequest{
		PlayerID: wxLogin.Profile.PlayerID, RoomID: roomResp.Room.RoomID,
	})
	if !reResp.Ok || reResp.BattleTicket == "" {
		t.Fatalf("reconnect ticket failed: %+v", reResp)
	}

	// 6. 幂等结算回调 + 永不过期战令领取
	settleBody, _ := json.Marshal(domain.SettlementCallbackRequest{
		MatchID: startResp.MatchID, RoomID: roomResp.Room.RoomID, Result: "victory", WavesCleared: 8, DurationSec: 210,
		Players: []domain.PlayerSettlementRow{
			{PlayerID: steamLogin.Profile.PlayerID, Kills: 48, PassXpEarned: 150, FestiveCoins: 90, IsMvp: true},
			{PlayerID: wxLogin.Profile.PlayerID, Kills: 22, RevivesAssisted: 1, PassXpEarned: 130, FestiveCoins: 80},
		},
	})
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/battle/settle", bytes.NewReader(settleBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Yifu-Signature", ticket.SignBody(settleBody, secret))
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("settlement callback %d failed: err=%v resp=%v", i, err, resp)
		}
		var sr domain.SettlementCallbackResponse
		_ = json.NewDecoder(resp.Body).Decode(&sr)
		_ = resp.Body.Close()
		if i == 1 && !sr.DuplicateIgnored {
			t.Fatalf("expected second settlement callback to be idempotently ignored")
		}
	}

	passResp, err := http.Get(ts.URL + "/api/v1/pass/status?playerId=" + steamLogin.Profile.PlayerID)
	if err != nil {
		t.Fatalf("pass status failed: %v", err)
	}
	var pass domain.TravelPassStatusResponse
	_ = json.NewDecoder(passResp.Body).Decode(&pass)
	_ = passResp.Body.Close()
	if !pass.NeverExpires || pass.ExpiresAtUnix != 0 || pass.CurrentXp != 150 {
		t.Fatalf("unexpected never-expiring travel pass state: %+v", pass)
	}

	// 领取 1 级免费+付费战令奖励
	_ = postJSON[map[string]any](t, ts.URL+"/api/v1/pass/claim", domain.ClaimPassRequest{
		PlayerID: steamLogin.Profile.PlayerID, Level: 1, PaidTrack: false,
	})
	_ = postJSON[map[string]any](t, ts.URL+"/api/v1/pass/claim", domain.ClaimPassRequest{
		PlayerID: steamLogin.Profile.PlayerID, Level: 1, PaidTrack: true,
	})
}

func TestFivePlayerPartyCap(t *testing.T) {
	svc, err := service.NewPlatformService(service.Config{
		SharedSecret:          "secret-5p",
		BattleHTTPBaseURL:     "http://127.0.0.1:1",
		BattleWSBaseURL:       "ws://127.0.0.1:1",
		PlatformPublicBaseURL: "http://127.0.0.1:18081",
	})
	if err != nil {
		t.Fatalf("init platform service: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, "secret-5p", "*").Handler())
	defer ts.Close()

	players := make([]string, 6)
	for i := 0; i < 6; i++ {
		login := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
			PlatformID: "webgl", DeviceID: "dev_5p_" + string(rune('a'+i)), Nickname: "道友" + string(rune('1'+i)),
		})
		players[i] = login.Profile.PlayerID
	}

	rm := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: players[0], Mode: "coop", MaxPlayers: 9, HeroID: "hero_daotong",
	})
	if rm.Room.MaxPlayers != 5 {
		t.Fatalf("expected maxPlayers capped at 5, got %d", rm.Room.MaxPlayers)
	}
	for i := 1; i < 5; i++ {
		joined := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/join", domain.JoinRoomRequest{
			PlayerID: players[i], RoomCode: rm.Room.RoomCode, HeroID: "hero_lingyi",
		})
		if len(joined.Room.Members) != i+1 {
			t.Fatalf("expected %d members, got %d", i+1, len(joined.Room.Members))
		}
	}

	overflowBody, _ := json.Marshal(domain.JoinRoomRequest{
		PlayerID: players[5], RoomCode: rm.Room.RoomCode, HeroID: "hero_leixiu",
	})
	resp, err := http.Post(ts.URL+"/api/v1/rooms/join", "application/json", bytes.NewReader(overflowBody))
	if err != nil {
		t.Fatalf("6th join request error: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 6th player rejected with 400 room is full, got %d", resp.StatusCode)
	}

	// 1v1 演武锁 2 人；镇妖斗法最多 10 人（5v5）；PvP 少于 2 人禁止开战；未知模式拒绝
	duel := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{PlayerID: players[5], Mode: "duel_1v1", MaxPlayers: 5})
	doufa := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{PlayerID: players[5], Mode: "doufa", MaxPlayers: 99})
	if duel.Room.MaxPlayers != 2 || doufa.Room.MaxPlayers != 10 {
		t.Fatalf("expected duel=2 doufa=10, got %d/%d", duel.Room.MaxPlayers, doufa.Room.MaxPlayers)
	}
	for _, c := range []struct{ path string; body any }{
		{"/api/v1/rooms/start", domain.StartRoomRequest{PlayerID: players[5], RoomID: duel.Room.RoomID}},
		{"/api/v1/rooms/create", domain.CreateRoomRequest{PlayerID: players[5], Mode: "battle_royale"}},
	} {
		b, _ := json.Marshal(c.body)
		r, err := http.Post(ts.URL+c.path, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s error: %v", c.path, err)
		}
		_ = r.Body.Close()
		if r.StatusCode < 400 { // start 失败由现有 handler 统一映射为 502
			t.Fatalf("expected rejection for %s, got %d", c.path, r.StatusCode)
		}
	}

	// 1v1 演武结算不污染 PvE BestWave，但仍照常发放永不过期战令经验
	settleResp := svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
		MatchID: "match_duel_bestwave_guard", RoomID: duel.Room.RoomID, Result: "pvp_finished",
		Mode: "duel_1v1", WinnerTeam: 0, WavesCleared: 7,
		Players: []domain.PlayerSettlementRow{{PlayerID: players[5], Kills: 1, PassXpEarned: 85, FestiveCoins: 30, Won: true}},
	})
	if !settleResp.Ok || settleResp.ProcessedPlayers != 1 {
		t.Fatalf("duel settlement callback failed: %+v", settleResp)
	}
	prof, err := svc.GetProfile(players[5])
	if err != nil || prof.BestWave != 0 || prof.TravelPassXp < 85 {
		t.Fatalf("duel must not inflate BestWave while still awarding pass XP, got BestWave=%d XP=%d err=%v", prof.BestWave, prof.TravelPassXp, err)
	}
}

func TestPersistencePaymentVerifyAndAnalyticsFunnel(t *testing.T) {
	dataPath := t.TempDir() + "/platform_state.json"
	paySecret := "pay-webhook-secret"

	svc1, err := service.NewPlatformService(service.Config{
		SharedSecret:          "secret-persist",
		PaymentWebhookSecret:  paySecret,
		DataFilePath:          dataPath,
		BattleHTTPBaseURL:     "http://127.0.0.1:1",
		BattleWSBaseURL:       "ws://127.0.0.1:1",
		PlatformPublicBaseURL: "http://127.0.0.1:18081",
	})
	if err != nil {
		t.Fatalf("init svc1: %v", err)
	}
	ts1 := httptest.NewServer(httpapi.NewServer(svc1, "secret-persist", "*").Handler())

	login := postJSON[domain.LoginResponse](t, ts1.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "wechat_minigame", DeviceID: "persist_wx_1", Nickname: "招财道友",
	})

	// 伪造签名必须被拒
	badBody, _ := json.Marshal(domain.VerifyPaymentRequest{
		PlayerID: login.Profile.PlayerID, PlatformID: "wechat_minigame",
		ItemID: "bundle_five_blessings_coop", ReceiptID: "wx_ord_001", Signature: "bad-sig", AmountCentsCNY: 3800,
	})
	badResp, err := http.Post(ts1.URL+"/api/v1/payments/verify", "application/json", bytes.NewReader(badBody))
	if err != nil || badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid signature rejected with 400, err=%v resp=%v", err, badResp)
	}
	_ = badResp.Body.Close()

	// 合法验签 + 幂等重放保护
	signPayload := login.Profile.PlayerID + "|bundle_five_blessings_coop|wx_ord_001|3800"
	sig := ticket.SignBody([]byte(signPayload), paySecret)
	v1 := postJSON[domain.VerifyPaymentResponse](t, ts1.URL+"/api/v1/payments/verify", domain.VerifyPaymentRequest{
		PlayerID: login.Profile.PlayerID, PlatformID: "wechat_minigame",
		ItemID: "bundle_five_blessings_coop", ReceiptID: "wx_ord_001", Signature: sig, AmountCentsCNY: 3800,
	})
	if !v1.Ok || v1.Duplicate || v1.CombatBonusGranted != 0 || v1.Order.AmountCentsCNY != 3800 {
		t.Fatalf("unexpected first verify payment response: %+v", v1)
	}
	v2 := postJSON[domain.VerifyPaymentResponse](t, ts1.URL+"/api/v1/payments/verify", domain.VerifyPaymentRequest{
		PlayerID: login.Profile.PlayerID, PlatformID: "wechat_minigame",
		ItemID: "bundle_five_blessings_coop", ReceiptID: "wx_ord_001", Signature: sig, AmountCentsCNY: 3800,
	})
	if !v2.Ok || !v2.Duplicate {
		t.Fatalf("expected duplicate receipt idempotent response, got %+v", v2)
	}

	// 记录漏斗事件并关闭 svc1 模拟进程重启
	_ = postJSON[map[string]any](t, ts1.URL+"/api/v1/analytics/event", domain.AnalyticsEventRequest{
		PlayerID: login.Profile.PlayerID, PlatformID: "wechat_minigame", EventName: "settlement_gift_click", Value: 1,
	})
	ts1.Close()

	// 重启新实例，验证玩家资产、订单账本与漏斗营收均完整恢复
	svc2, err := service.NewPlatformService(service.Config{
		SharedSecret:          "secret-persist",
		PaymentWebhookSecret:  paySecret,
		DataFilePath:          dataPath,
		BattleHTTPBaseURL:     "http://127.0.0.1:1",
		BattleWSBaseURL:       "ws://127.0.0.1:1",
		PlatformPublicBaseURL: "http://127.0.0.1:18081",
	})
	if err != nil {
		t.Fatalf("init svc2 from persisted file: %v", err)
	}
	ts2 := httptest.NewServer(httpapi.NewServer(svc2, "secret-persist", "*").Handler())
	defer ts2.Close()

	ordResp, err := http.Get(ts2.URL + "/api/v1/orders?playerId=" + login.Profile.PlayerID)
	if err != nil {
		t.Fatalf("get orders failed: %v", err)
	}
	var orders domain.OrderListResponse
	_ = json.NewDecoder(ordResp.Body).Decode(&orders)
	_ = ordResp.Body.Close()
	if !orders.Ok || len(orders.Orders) != 1 || orders.Orders[0].ReceiptID != "wx_ord_001" {
		t.Fatalf("expected 1 persisted order after restart, got %+v", orders)
	}

	sumResp, err := http.Get(ts2.URL + "/api/v1/analytics/summary")
	if err != nil {
		t.Fatalf("get analytics summary failed: %v", err)
	}
	var summary domain.AnalyticsSummaryResponse
	_ = json.NewDecoder(sumResp.Body).Decode(&summary)
	_ = sumResp.Body.Close()
	if !summary.Ok || summary.TotalPlayers != 1 || summary.TotalOrders != 1 || summary.TotalRevenueCentsCNY != 3800 {
		t.Fatalf("unexpected persisted analytics summary: %+v", summary)
	}
}

func TestRotationForgeAndQuickMatchmakingWithIndivisibleParty(t *testing.T) {
	secret := "mm-secret"
	var lastExpected []string
	battleMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ExpectedPlayerIDs []string `json:"expectedPlayerIds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		lastExpected = body.ExpectedPlayerIDs
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer battleMock.Close()

	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleMock.URL,
		BattleWSBaseURL:       "ws://battle.local",
		PlatformPublicBaseURL: "http://platform.local",
		SharedSecret:          secret,
	})
	if err != nil {
		t.Fatalf("init svc: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, secret, "*").Handler())
	defer ts.Close()

	// 1. 周常五行词缀与娱乐轮换查询
	rotResp, err := http.Get(ts.URL + "/api/v1/rotation/current")
	if err != nil {
		t.Fatalf("get rotation: %v", err)
	}
	var rot domain.RotationInfoResponse
	_ = json.NewDecoder(rotResp.Body).Decode(&rot)
	_ = rotResp.Body.Close()
	if !rot.Ok || rot.WeeklyAffixID == "" || rot.FeaturedMode == "" || rot.CloneWeaponID == "" {
		t.Fatalf("invalid rotation response: %+v", rot)
	}

	// 2. 免费 PvE 炼器台：初始 80 灵粹，0->1 必成消耗 30，永不掉级
	p := make([]string, 4)
	for i := 0; i < 4; i++ {
		lr := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
			PlatformID: "webgl", DeviceID: "mm_dev_" + string(rune('a'+i)), Nickname: "道友" + string(rune('A'+i)),
		})
		p[i] = lr.Profile.PlayerID
		if lr.Profile.ForgeEssence != 80 || len(lr.Profile.ForgeTiers) != 4 {
			t.Fatalf("expected starter forge essence 80 and 4 slots, got %+v", lr.Profile)
		}
	}
	fr := postJSON[domain.ForgeEnhanceResponse](t, ts.URL+"/api/v1/forge/enhance", domain.ForgeEnhanceRequest{
		PlayerID: p[0], SlotIndex: 0,
	})
	if !fr.Ok || !fr.Succeeded || fr.NewTier != 1 || fr.EssenceLeft != 50 {
		t.Fatalf("tier 0->1 forge must succeed with 30 essence, got %+v", fr)
	}

	// 3. 1v1 快速匹配：第 1 人 queued，第 2 人入队即瞬间 matched
	q1 := postJSON[domain.MatchmakingStatusResponse](t, ts.URL+"/api/v1/matchmaking/enqueue", domain.MatchmakingEnqueueRequest{
		PlayerID: p[0], Mode: "duel_1v1", HeroID: "hero_daotong",
	})
	if q1.Status != "queued" {
		t.Fatalf("first duel player must be queued, got %+v", q1)
	}
	q2 := postJSON[domain.MatchmakingStatusResponse](t, ts.URL+"/api/v1/matchmaking/enqueue", domain.MatchmakingEnqueueRequest{
		PlayerID: p[1], Mode: "duel_1v1", HeroID: "hero_leixiu",
	})
	if q2.Status != "matched" || q2.BattleWsUrl == "" {
		t.Fatalf("second duel player must match immediately, got %+v", q2)
	}

	// 4. 不可拆小队（p[0]+p[1] 组房）+ 2 名散人（p[2], p[3]）混排阴阳易势斗法：满 8s 动态扩窗成 2v2 且好友同队！
	rm := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: p[0], Mode: "polarity_doufa", MaxPlayers: 10, FormationID: "formation_fengyang",
	})
	_ = postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/join", domain.JoinRoomRequest{
		PlayerID: p[1], RoomCode: rm.Room.RoomCode, HeroID: "hero_lingyi",
	})
	_, err = svc.EnqueueMatchmaking(domain.MatchmakingEnqueueRequest{PlayerID: p[0], Mode: "polarity_doufa", RoomID: rm.Room.RoomID})
	if err != nil {
		t.Fatalf("enqueue premade: %v", err)
	}
	_, _ = svc.EnqueueMatchmaking(domain.MatchmakingEnqueueRequest{PlayerID: p[2], Mode: "polarity_doufa"})
	_, _ = svc.EnqueueMatchmaking(domain.MatchmakingEnqueueRequest{PlayerID: p[3], Mode: "polarity_doufa"})
	// 推进时钟 +9s 触发动态扩窗成 2v2
	st := svc.GetMatchmakingStatus(p[0], time.Now().Add(9*time.Second))
	if st.Status != "matched" || len(lastExpected) != 4 {
		t.Fatalf("expected relaxed 2v2 match after 9s, status=%+v expected=%v", st, lastExpected)
	}
	// p[0] 与 p[1] 必须在同奇偶下标（即战斗服同一阵营）
	idx0, idx1 := -1, -1
	for i, id := range lastExpected {
		if id == p[0] {
			idx0 = i
		}
		if id == p[1] {
			idx1 = i
		}
	}
	if idx0 < 0 || idx1 < 0 || idx0%2 != idx1%2 {
		t.Fatalf("premade party must stay on same team (same parity), expected=%v", lastExpected)
	}
}

func TestTravelPassBookshelfCompleteSetTrialAndCelebration(t *testing.T) {
	items := monetization.DefaultCatalog()
	books := monetization.DefaultTravelPassBooks()
	if err := monetization.ValidatePassBooks(items, books); err != nil {
		t.Fatalf("default pass books failed validation: %v", err)
	}
	if len(books) < 3 {
		t.Fatalf("expected at least 3 never-expiring travel pass books, got %d", len(books))
	}

	secret := "rev-test-secret"
	battleMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer battleMock.Close()

	dataPath := t.TempDir() + "/rev_state.json"
	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleMock.URL,
		BattleWSBaseURL:       "ws://battle.local",
		PlatformPublicBaseURL: "http://platform.local",
		SharedSecret:          secret,
		DataFilePath:          dataPath,
	})
	if err != nil {
		t.Fatalf("init svc: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, secret, "*").Handler())
	defer ts.Close()

	l1 := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "steam", DeviceID: "rev_p1", Nickname: "书架道友",
	})
	l2 := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "wechat_minigame", DeviceID: "rev_p2", Nickname: "试穿队友",
	})
	p1, p2 := l1.Profile.PlayerID, l2.Profile.PlayerID

	// 1. 多卷永不过期游历手记书架：单本加点（不同时刷多本）+ 满级自动顺延下一本
	_ = svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
		MatchID: "m_book_1", Result: "victory", WavesCleared: 6,
		Players: []domain.PlayerSettlementRow{{PlayerID: p1, PassXpEarned: 500, FestiveCoins: 200}},
	})
	sel2 := postJSON[domain.TravelPassStatusResponse](t, ts.URL+"/api/v1/pass/select", domain.SelectPassRequest{
		PlayerID: p1, PassID: "travel_pass_wuyue_v2",
	})
	if !sel2.Ok || sel2.ActivePassID != "travel_pass_wuyue_v2" || sel2.CurrentXp != 0 || len(sel2.Books) != 4 {
		t.Fatalf("unexpected bookshelf select response: %+v", sel2)
	}
	if sel2.Books[0].CurrentXp != 500 || sel2.Books[1].CurrentXp != 0 || sel2.Books[2].CurrentXp != 0 {
		t.Fatalf("xp must only credit active book without double-crediting others: %+v", sel2.Books)
	}
	// 注入 1000 XP 到第 2 卷（上限 920），溢出 80 XP 必须自动顺延到第 3 卷
	_ = svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
		MatchID: "m_book_2", Result: "victory", WavesCleared: 8,
		Players: []domain.PlayerSettlementRow{{PlayerID: p1, PassXpEarned: 1000, FestiveCoins: 200}},
	})
	stResp, err := http.Get(ts.URL + "/api/v1/pass/status?playerId=" + p1 + "&passId=travel_pass_wuyue_v2")
	if err != nil {
		t.Fatalf("get pass status: %v", err)
	}
	var st2 domain.TravelPassStatusResponse
	_ = json.NewDecoder(stResp.Body).Decode(&st2)
	_ = stResp.Body.Close()
	if st2.CurrentXp != 920 || st2.ActivePassID != "travel_pass_classics_v3" || st2.Books[2].CurrentXp != 80 {
		t.Fatalf("expected book 2 capped at 920 and 80 xp rolled into book 3, got %+v", st2)
	}
	// 解锁第 2 卷并领 Lv.5 典藏（获得聚宝仙茶全队庭院主题）
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: p1, ItemID: "travel_pass_wuyue_v2", PayWithCoins: false,
	})
	_ = postJSON[map[string]any](t, ts.URL+"/api/v1/pass/claim", domain.ClaimPassRequest{
		PlayerID: p1, PassID: "travel_pass_wuyue_v2", Level: 5, PaidTrack: true,
	})

	// 2. Steam 式套装按缺口自动折算补齐包 + 报价防呆 + 集齐拦截
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: p1, ItemID: "vfx_talisman_golden_ingot", PayWithCoins: false,
	})
	catResp, err := http.Get(ts.URL + "/api/v1/shop/catalog?playerId=" + p1)
	if err != nil {
		t.Fatalf("get catalog: %v", err)
	}
	var cat domain.ShopCatalogResponse
	_ = json.NewDecoder(catResp.Body).Decode(&cat)
	_ = catResp.Body.Close()
	var trio *monetization.CatalogItem
	for i := range cat.Items {
		if cat.Items[i].ItemID == "bundle_vfx_trio" {
			trio = &cat.Items[i]
			break
		}
	}
	if trio == nil || trio.OwnedInBundleCount != 1 || len(trio.MissingItemIDs) != 2 || trio.EffectivePriceCentsCNY != 1575 {
		t.Fatalf("expected prorated bundle_vfx_trio 1575 cents for 2 missing items, got %+v", trio)
	}
	// 传旧原价 2200 必须被报价防呆拦截
	staleBody, _ := json.Marshal(domain.PurchaseRequest{
		PlayerID: p1, ItemID: "bundle_vfx_trio", PayWithCoins: false, ExpectedPriceCentsCNY: 2200,
	})
	staleResp, err := http.Post(ts.URL+"/api/v1/shop/purchase", "application/json", bytes.NewReader(staleBody))
	if err != nil || staleResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected stale bundle quote rejected 400, err=%v resp=%v", err, staleResp)
	}
	_ = staleResp.Body.Close()
	// 按正确折算价 1575 补齐成功，再买一次已集齐包必须拒绝
	buyTrio := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: p1, ItemID: "bundle_vfx_trio", PayWithCoins: false, ExpectedPriceCentsCNY: 1575,
	})
	if !buyTrio.Ok || buyTrio.PaidAmountCentsCNY != 1575 || buyTrio.CombatBonusGranted != 0 {
		t.Fatalf("unexpected prorated bundle buy response: %+v", buyTrio)
	}
	dupBundleBody, _ := json.Marshal(domain.PurchaseRequest{PlayerID: p1, ItemID: "bundle_vfx_trio", PayWithCoins: false})
	dupBundleResp, err := http.Post(ts.URL+"/api/v1/shop/purchase", "application/json", bytes.NewReader(dupBundleBody))
	if err != nil || dupBundleResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected completed bundle re-buy rejected 400, err=%v resp=%v", err, dupBundleResp)
	}
	_ = dupBundleResp.Body.Close()

	// 3. 1 小时免费试穿种草：不进 ownedItemIds、同件仅限 1 次、进房立即全队共享且写入战斗票据
	tr := postJSON[domain.StartTrialResponse](t, ts.URL+"/api/v1/shop/trial", domain.StartTrialRequest{
		PlayerID: p2, ItemID: "theme_immortal_tea_pavilion",
	})
	if !tr.Ok || tr.DurationSec != 3600 || tr.CombatBonusGranted != 0 {
		t.Fatalf("unexpected trial response: %+v", tr)
	}
	for _, id := range tr.Profile.OwnedItemIDs {
		if id == "theme_immortal_tea_pavilion" {
			t.Fatalf("trial item must never be added to ownedItemIds")
		}
	}
	tr2Body, _ := json.Marshal(domain.StartTrialRequest{PlayerID: p2, ItemID: "theme_immortal_tea_pavilion"})
	tr2Resp, err := http.Post(ts.URL+"/api/v1/shop/trial", "application/json", bytes.NewReader(tr2Body))
	if err != nil || tr2Resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected second trial on same item rejected 400, err=%v resp=%v", err, tr2Resp)
	}
	_ = tr2Resp.Body.Close()

	rm := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: p2, Mode: "coop", MaxPlayers: 5, HeroID: "hero_lingyi",
	})
	if rm.Room.SharedRoomThemeID != "theme_immortal_tea_pavilion" || rm.Room.SharedThemeCombatBonus != 0 {
		t.Fatalf("expected active trial room theme shared in room, got %+v", rm.Room)
	}
	_ = postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/join", domain.JoinRoomRequest{
		PlayerID: p1, RoomCode: rm.Room.RoomCode, HeroID: "hero_daotong",
	})

	// 4. 开黑同乐礼炮：燃放 + 队友沾喜气幂等领取 + 同房最多 3 场防刷屏 + 周 300 币软顶
	cast1 := postJSON[domain.RoomCelebrateResponse](t, ts.URL+"/api/v1/rooms/celebrate", domain.RoomCelebrateRequest{
		PlayerID: p1, RoomID: rm.Room.RoomID, ItemID: "celebration_firework", PayWithCoins: true,
	})
	if !cast1.Ok || cast1.CombatBonusGranted != 0 || cast1.Celebration.RewardCoins != 35 {
		t.Fatalf("unexpected celebration cast: %+v", cast1)
	}
	claim1 := postJSON[domain.ClaimCelebrationResponse](t, ts.URL+"/api/v1/rooms/celebrate/claim", domain.ClaimCelebrationRequest{
		PlayerID: p2, RoomID: rm.Room.RoomID, CelebrationID: cast1.Celebration.CelebrationID,
	})
	if !claim1.Ok || claim1.CoinsGranted != 35 || claim1.WeeklyCoinsUsed != 35 || claim1.WeeklyCoinsCap != 300 {
		t.Fatalf("unexpected celebration claim: %+v", claim1)
	}
	// 同一庆典重复领取必须拒回
	dupClaimBody, _ := json.Marshal(domain.ClaimCelebrationRequest{
		PlayerID: p2, RoomID: rm.Room.RoomID, CelebrationID: cast1.Celebration.CelebrationID,
	})
	dupClaimResp, err := http.Post(ts.URL+"/api/v1/rooms/celebrate/claim", "application/json", bytes.NewReader(dupClaimBody))
	if err != nil || dupClaimResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected duplicate celebration claim rejected 400, err=%v resp=%v", err, dupClaimResp)
	}
	_ = dupClaimResp.Body.Close()
	// 同房再放 2 场凑满 3 场，第 4 场必须被防刷屏上限拒回
	_ = postJSON[domain.RoomCelebrateResponse](t, ts.URL+"/api/v1/rooms/celebrate", domain.RoomCelebrateRequest{
		PlayerID: p1, RoomID: rm.Room.RoomID, ItemID: "celebration_tea_feast", PayWithCoins: false, PlatformReceipt: "cel_r2",
	})
	_ = postJSON[domain.RoomCelebrateResponse](t, ts.URL+"/api/v1/rooms/celebrate", domain.RoomCelebrateRequest{
		PlayerID: p1, RoomID: rm.Room.RoomID, ItemID: "celebration_tea_feast", PayWithCoins: false, PlatformReceipt: "cel_r3",
	})
	overflowCelBody, _ := json.Marshal(domain.RoomCelebrateRequest{
		PlayerID: p1, RoomID: rm.Room.RoomID, ItemID: "celebration_firework", PayWithCoins: false, PlatformReceipt: "cel_r4",
	})
	overflowCelResp, err := http.Post(ts.URL+"/api/v1/rooms/celebrate", "application/json", bytes.NewReader(overflowCelBody))
	if err != nil || overflowCelResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 4th concurrent room celebration rejected 400, err=%v resp=%v", err, overflowCelResp)
	}
	_ = overflowCelResp.Body.Close()

	// 验证周 300 灵币软上限：p2 已领 35，跨房连续再领 5 次 70 币仙茶席，最终每周实得严格封顶 300 币
	now := time.Now()
	totalAfter := claim1.WeeklyCoinsUsed
	for i := 0; i < 5; i++ {
		rExtra, err := svc.CreateRoom(domain.CreateRoomRequest{PlayerID: p1, Mode: "coop", MaxPlayers: 5})
		if err != nil {
			t.Fatalf("create extra room: %v", err)
		}
		_, _ = svc.JoinRoom(domain.JoinRoomRequest{PlayerID: p2, RoomCode: rExtra.RoomCode})
		cExtra, err := svc.CastRoomCelebration(domain.RoomCelebrateRequest{
			PlayerID: p1, RoomID: rExtra.RoomID, ItemID: "celebration_tea_feast", PayWithCoins: false,
		}, now)
		if err != nil {
			t.Fatalf("cast extra tea feast: %v", err)
		}
		cl, err := svc.ClaimRoomCelebration(domain.ClaimCelebrationRequest{
			PlayerID: p2, RoomID: rExtra.RoomID, CelebrationID: cExtra.Celebration.CelebrationID,
		}, now)
		if err != nil {
			t.Fatalf("claim extra tea feast: %v", err)
		}
		totalAfter = cl.WeeklyCoinsUsed
		if i == 4 && cl.CoinsGranted != 0 {
			t.Fatalf("expected 0 coins granted once weekly 300 cap reached, got %+v", cl)
		}
	}
	if totalAfter != 300 {
		t.Fatalf("expected weekly celebration cap enforced at 300, got %d", totalAfter)
	}
}

func TestPetsTauntBannerAndLightCardMonetization(t *testing.T) {
	secret := "pet-light-secret"
	battleMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer battleMock.Close()

	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleMock.URL,
		BattleWSBaseURL:       "ws://battle.local",
		PlatformPublicBaseURL: "http://platform.local",
		SharedSecret:          secret,
	})
	if err != nil {
		t.Fatalf("init svc: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, secret, "*").Handler())
	defer ts.Close()

	// 1. 新手默认免费携带青云小灵狐（0 数值）
	lr := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "webgl", DeviceID: "pet_dev_1", Nickname: "灵宠道友",
	})
	pid := lr.Profile.PlayerID
	if lr.Profile.EquippedPetID != "pet_fox_free" {
		t.Fatalf("expected default free pet_fox_free, got %q", lr.Profile.EquippedPetID)
	}

	// 2. 1 小时免费试穿招财金蟾崽 + 斗法空投喜报旗，自动同步到房间成员与战斗票据
	trPet := postJSON[domain.StartTrialResponse](t, ts.URL+"/api/v1/shop/trial", domain.StartTrialRequest{
		PlayerID: pid, ItemID: "pet_gold_toad_cub",
	})
	if !trPet.Ok || trPet.Category != "pet_skin" || trPet.CombatBonusGranted != 0 {
		t.Fatalf("pet trial failed: %+v", trPet)
	}
	trTaunt := postJSON[domain.StartTrialResponse](t, ts.URL+"/api/v1/shop/trial", domain.StartTrialRequest{
		PlayerID: pid, ItemID: "taunt_airdrop_caishen",
	})
	if !trTaunt.Ok || trTaunt.Category != "taunt_banner" || trTaunt.CombatBonusGranted != 0 {
		t.Fatalf("taunt trial failed: %+v", trTaunt)
	}
	rm := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: pid, Mode: "coop", MaxPlayers: 5, HeroID: "hero_daotong",
	})
	if len(rm.Room.Members) != 1 || rm.Room.Members[0].EquippedPetID != "pet_gold_toad_cub" || rm.Room.Members[0].EquippedTauntID != "taunt_airdrop_caishen" {
		t.Fatalf("expected active trial pet & taunt on room member, got %+v", rm.Room.Members)
	}
	start := postJSON[domain.StartRoomResponse](t, ts.URL+"/api/v1/rooms/start", domain.StartRoomRequest{
		PlayerID: pid, RoomID: rm.Room.RoomID,
	})
	claims, err := ticket.VerifyBattleTicket(start.PlayerGrants[0].BattleTicket, secret, time.Now())
	if err != nil || claims.EquippedPetID != "pet_gold_toad_cub" || claims.EquippedTauntID != "taunt_airdrop_caishen" || claims.CombatBonus != 0 {
		t.Fatalf("expected trial pet & taunt in signed battle ticket, claims=%+v err=%v", claims, err)
	}

	// 3. 购买仙途轻享卡（30天 · 0打卡）：支持续费叠加、解锁每周 3 次重复试穿、结算纯外观灵币 +20%
	buyCard := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pid, ItemID: "light_card_monthly", PayWithCoins: false,
	})
	if !buyCard.Ok || buyCard.CombatBonusGranted != 0 || buyCard.Profile.LightCardExpiresAtUnix <= time.Now().Unix()+29*86400 {
		t.Fatalf("expected light card 30d expiry, got %+v", buyCard)
	}
	// 使用轻享卡周试穿额度再次试穿 pet_gold_toad_cub 必须成功并计数 +1
	reTrial := postJSON[domain.StartTrialResponse](t, ts.URL+"/api/v1/shop/trial", domain.StartTrialRequest{
		PlayerID: pid, ItemID: "pet_gold_toad_cub",
	})
	if !reTrial.Ok || reTrial.Profile.LightCardWeeklyTrialsUsed != 1 {
		t.Fatalf("expected light card weekly re-trial succeeded with count 1, got %+v", reTrial)
	}
	coinsBefore := reTrial.Profile.FestiveCoins
	_ = svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
		MatchID: "m_light_bonus", RoomID: rm.Room.RoomID, Result: "victory", WavesCleared: 4,
		Players: []domain.PlayerSettlementRow{{PlayerID: pid, PassXpEarned: 100, FestiveCoins: 100}},
	})
	profAfter, err := svc.GetProfile(pid)
	if err != nil || profAfter.FestiveCoins != coinsBefore+120 {
		t.Fatalf("expected +20%% cosmetic coins (120) with light card, before=%d after=%d err=%v", coinsBefore, profAfter.FestiveCoins, err)
	}

	// 4. 购买丹炉小玉兔自动装备，并支持随时免费切回青云小灵狐
	buyPet := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pid, ItemID: "pet_jade_rabbit", PayWithCoins: false,
	})
	if !buyPet.Ok || buyPet.Profile.EquippedPetID != "pet_jade_rabbit" {
		t.Fatalf("expected auto-equip pet_jade_rabbit on first pet purchase, got %+v", buyPet.Profile)
	}
	eqFree := postJSON[struct {
		Ok      bool                 `json:"ok"`
		Profile domain.PlayerProfile `json:"profile"`
	}](t, ts.URL+"/api/v1/shop/equip", domain.EquipRequest{
		PlayerID: pid, HeroID: "hero_daotong", ItemID: "pet_fox_free",
	})
	if !eqFree.Ok || eqFree.Profile.EquippedPetID != "pet_fox_free" {
		t.Fatalf("expected free switch back to pet_fox_free, got %+v", eqFree)
	}
}

func TestIaaTrialExtendQuarterlyCardPresetsAndHighlights(t *testing.T) {
	secret := "iaa-presets-secret"
	battleMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer battleMock.Close()

	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleMock.URL,
		BattleWSBaseURL:       "ws://battle.local",
		PlatformPublicBaseURL: "http://platform.local",
		SharedSecret:          secret,
		RewardedAdSlotEnabled: true,
	})
	if err != nil {
		t.Fatalf("init svc: %v", err)
	}
	ts := httptest.NewServer(httpapi.NewServer(svc, secret, "*").Handler())
	defer ts.Close()

	lWx := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "wechat_minigame", DeviceID: "iaa_wx_1", Nickname: "小游戏道友",
	})
	lPc := postJSON[domain.LoginResponse](t, ts.URL+"/api/v1/auth/login", domain.LoginRequest{
		PlatformID: "steam", DeviceID: "iaa_pc_1", Nickname: "买断道友",
	})
	pWx, pPc := lWx.Profile.PlayerID, lPc.Profile.PlayerID

	// 1. 按需 IAA 观影续 1 小时试穿（不进 ownedItemIds、周限 7 次）+ PC 端硬禁激励广告
	pcAdBody, _ := json.Marshal(domain.ClaimRewardedAdRequest{
		PlayerID: pPc, PlatformID: "steam", SlotID: "shop_trial_extend", TargetItemID: "damage_font_spring_gold", UserInitiated: true,
	})
	pcAdResp, err := http.Post(ts.URL+"/api/v1/ads/rewarded/claim", "application/json", bytes.NewReader(pcAdBody))
	if err != nil || pcAdResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected PC rewarded ad rejected 400, err=%v resp=%v", err, pcAdResp)
	}
	_ = pcAdResp.Body.Close()

	for i := 1; i <= 7; i++ {
		ext := postJSON[domain.ClaimRewardedAdResponse](t, ts.URL+"/api/v1/ads/rewarded/claim", domain.ClaimRewardedAdRequest{
			PlayerID: pWx, PlatformID: "wechat_minigame", SlotID: "shop_trial_extend", TargetItemID: "damage_font_spring_gold", UserInitiated: true,
		})
		if !ext.Ok || ext.CombatBonusGranted != 0 || ext.WeeklyUsed != i || ext.WeeklyCap != 7 || ext.TrialExtendedItemID != "damage_font_spring_gold" {
			t.Fatalf("unexpected trial extend #%d: %+v", i, ext)
		}
		for _, id := range ext.Profile.OwnedItemIDs {
			if id == "damage_font_spring_gold" {
				t.Fatalf("ad trial extend must never add item to ownedItemIds")
			}
		}
	}
	overExtBody, _ := json.Marshal(domain.ClaimRewardedAdRequest{
		PlayerID: pWx, PlatformID: "wechat_minigame", SlotID: "shop_trial_extend", TargetItemID: "damage_font_spring_gold", UserInitiated: true,
	})
	overExtResp, err := http.Post(ts.URL+"/api/v1/ads/rewarded/claim", "application/json", bytes.NewReader(overExtBody))
	if err != nil || overExtResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 8th weekly ad trial extend rejected 400, err=%v resp=%v", err, overExtResp)
	}
	_ = overExtResp.Body.Close()

	// 自愿观影礼袋周限 14 次
	for i := 1; i <= 14; i++ {
		bag := postJSON[domain.ClaimRewardedAdResponse](t, ts.URL+"/api/v1/ads/rewarded/claim", domain.ClaimRewardedAdRequest{
			PlayerID: pWx, PlatformID: "wechat_minigame", SlotID: "lobby_voluntary_bag", UserInitiated: true,
		})
		if !bag.Ok || bag.RewardCoinsGranted != 40 || bag.WeeklyUsed != i || bag.WeeklyCap != 14 {
			t.Fatalf("unexpected ad bag #%d: %+v", i, bag)
		}
	}
	overBagBody, _ := json.Marshal(domain.ClaimRewardedAdRequest{
		PlayerID: pWx, PlatformID: "wechat_minigame", SlotID: "lobby_voluntary_bag", UserInitiated: true,
	})
	overBagResp, err := http.Post(ts.URL+"/api/v1/ads/rewarded/claim", "application/json", bytes.NewReader(overBagBody))
	if err != nil || overBagResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 15th weekly ad bag rejected 400, err=%v resp=%v", err, overBagResp)
	}
	_ = overBagResp.Body.Close()

	// 2. 仙途季享卡 90 天 + 180 天叠加上限拦截 + 激活期临时 +1 套快捷预设槽
	q1 := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pWx, ItemID: "light_card_quarterly", PayWithCoins: false,
	})
	if !q1.Ok || q1.CombatBonusGranted != 0 || q1.Profile.PresetSlotCap != 3 || q1.Profile.LightCardExpiresAtUnix <= time.Now().Unix()+89*86400 {
		t.Fatalf("expected quarterly light card 90d & preset cap 3, got %+v", q1)
	}
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pWx, ItemID: "light_card_quarterly", PayWithCoins: false,
	})
	// 已叠加 180 天，再买 30 天轻享卡必须被 180 天上限拦截
	overCardBody, _ := json.Marshal(domain.PurchaseRequest{
		PlayerID: pWx, ItemID: "light_card_monthly", PayWithCoins: false,
	})
	overCardResp, err := http.Post(ts.URL+"/api/v1/shop/purchase", "application/json", bytes.NewReader(overCardBody))
	if err != nil || overCardResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected light card stack >180d rejected 400, err=%v resp=%v", err, overCardResp)
	}
	_ = overCardResp.Body.Close()

	// 3. 灵宠三瑞补齐包按缺口 75 折 + 十殿奇境 DLC 单调补齐报价与全队共享
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "pet_jade_rabbit", PayWithCoins: false,
	})
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "damage_font_spring_gold", PayWithCoins: false,
	})
	catResp, err := http.Get(ts.URL + "/api/v1/shop/catalog?playerId=" + pPc)
	if err != nil {
		t.Fatalf("get catalog: %v", err)
	}
	var cat domain.ShopCatalogResponse
	_ = json.NewDecoder(catResp.Body).Decode(&cat)
	_ = catResp.Body.Close()
	var petsBundle, tenRealmsDlc *monetization.CatalogItem
	for i := range cat.Items {
		if cat.Items[i].ItemID == "bundle_pets_trio" {
			petsBundle = &cat.Items[i]
		}
		if cat.Items[i].ItemID == "dlc_ten_realms_expedition" {
			tenRealmsDlc = &cat.Items[i]
		}
	}
	// 缺 pet_gold_toad_cub(1200) + pet_nian_lion_cub(1500) = 2700 * 75% = 2025 分
	if petsBundle == nil || petsBundle.OwnedInBundleCount != 1 || petsBundle.EffectivePriceCentsCNY != 2025 {
		t.Fatalf("expected bundle_pets_trio prorated 2025 cents, got %+v", petsBundle)
	}
	// 十殿 DLC 底价 600 + 缺 seal_settlement_caishen(600) * 80% = 1080 分
	if tenRealmsDlc == nil || tenRealmsDlc.OwnedInBundleCount != 1 || tenRealmsDlc.EffectivePriceCentsCNY != 1080 {
		t.Fatalf("expected dlc_ten_realms_expedition prorated 1080 cents, got %+v", tenRealmsDlc)
	}
	// 再单独买齐 seal_settlement_caishen 后，DLC 仍可以底价 600 分买下秘境全队共享
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "seal_settlement_caishen", PayWithCoins: false,
	})
	buyDlc := postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "dlc_ten_realms_expedition", PayWithCoins: false, ExpectedPriceCentsCNY: 600,
	})
	if !buyDlc.Ok || buyDlc.PaidAmountCentsCNY != 600 || buyDlc.CombatBonusGranted != 0 {
		t.Fatalf("expected dlc_ten_realms_expedition floor buy 600 cents, got %+v", buyDlc)
	}
	rm := postJSON[domain.RoomResponse](t, ts.URL+"/api/v1/rooms/create", domain.CreateRoomRequest{
		PlayerID: pPc, Mode: "coop", MaxPlayers: 5, HeroID: "hero_daotong",
	})
	if rm.Room.SharedDlcID != "dlc_ten_realms_expedition" || rm.Room.SharedThemeCombatBonus != 0 {
		t.Fatalf("expected dlc_ten_realms_expedition shared with room, got %+v", rm.Room)
	}

	// 4. 轻便利：快捷预设保存/上限/扩容/删除 + 结算记录与精彩战绩收藏/上限/扩容/取消
	for i := 1; i <= 2; i++ {
		pr := postJSON[domain.PresetResponse](t, ts.URL+"/api/v1/presets/save", domain.SavePresetRequest{
			PlayerID: pPc, Name: fmt.Sprintf("预设%d", i), Mode: "coop", HeroID: "hero_daotong", FormationID: "bagua", Affixes: []string{"double_boss"},
		})
		if !pr.Ok || pr.PresetSlotCap != 2 || len(pr.LoadoutPresets) != i {
			t.Fatalf("unexpected preset save #%d: %+v", i, pr)
		}
	}
	overPreBody, _ := json.Marshal(domain.SavePresetRequest{
		PlayerID: pPc, Name: "超限预设", Mode: "coop", HeroID: "hero_lingyi",
	})
	overPreResp, err := http.Post(ts.URL+"/api/v1/presets/save", "application/json", bytes.NewReader(overPreBody))
	if err != nil || overPreResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 3rd free preset rejected 400, err=%v resp=%v", err, overPreResp)
	}
	_ = overPreResp.Body.Close()
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "preset_slot_expand", PayWithCoins: false,
	})
	pr3 := postJSON[domain.PresetResponse](t, ts.URL+"/api/v1/presets/save", domain.SavePresetRequest{
		PlayerID: pPc, Name: "扩容第3套", Mode: "doufa_1v1", HeroID: "hero_jianxia",
	})
	if !pr3.Ok || pr3.PresetSlotCap != 5 || len(pr3.LoadoutPresets) != 3 {
		t.Fatalf("expected expanded preset cap 5, got %+v", pr3)
	}
	delRes := postJSON[domain.PresetResponse](t, ts.URL+"/api/v1/presets/delete", domain.DeletePresetRequest{
		PlayerID: pPc, PresetID: pr3.LoadoutPresets[2].PresetID,
	})
	if !delRes.Ok || len(delRes.LoadoutPresets) != 2 {
		t.Fatalf("expected preset deleted, got %+v", delRes)
	}

	// 战绩收藏：写入 6 场结算并收藏前 5 场，第 6 场被 5 席免费上限拦截，扩容至 20 席后可收藏并支持取消
	for i := 1; i <= 6; i++ {
		_ = svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
			MatchID: fmt.Sprintf("m_hl_%d", i), Mode: "coop", Result: "victory", WavesCleared: 8, DurationSec: 210,
			Players: []domain.PlayerSettlementRow{{PlayerID: pPc, HeroID: "hero_daotong", Kills: 88, IsMvp: true, PassXpEarned: 100, FestiveCoins: 50}},
		})
	}
	for i := 1; i <= 5; i++ {
		pin := postJSON[domain.HighlightResponse](t, ts.URL+"/api/v1/highlights/pin", domain.PinHighlightRequest{
			PlayerID: pPc, MatchID: fmt.Sprintf("m_hl_%d", i),
		})
		if !pin.Ok || pin.HighlightSlotCap != 5 || len(pin.PinnedHighlights) != i {
			t.Fatalf("unexpected pin #%d: %+v", i, pin)
		}
	}
	overPinBody, _ := json.Marshal(domain.PinHighlightRequest{PlayerID: pPc, MatchID: "m_hl_6"})
	overPinResp, err := http.Post(ts.URL+"/api/v1/highlights/pin", "application/json", bytes.NewReader(overPinBody))
	if err != nil || overPinResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 6th free highlight pin rejected 400, err=%v resp=%v", err, overPinResp)
	}
	_ = overPinResp.Body.Close()
	_ = postJSON[domain.PurchaseResponse](t, ts.URL+"/api/v1/shop/purchase", domain.PurchaseRequest{
		PlayerID: pPc, ItemID: "highlight_vault_expand", PayWithCoins: false,
	})
	pin6 := postJSON[domain.HighlightResponse](t, ts.URL+"/api/v1/highlights/pin", domain.PinHighlightRequest{
		PlayerID: pPc, MatchID: "m_hl_6",
	})
	if !pin6.Ok || pin6.HighlightSlotCap != 20 || len(pin6.PinnedHighlights) != 6 {
		t.Fatalf("expected expanded highlight vault cap 20, got %+v", pin6)
	}
	unpin := postJSON[domain.HighlightResponse](t, ts.URL+"/api/v1/highlights/unpin", domain.UnpinHighlightRequest{
		PlayerID: pPc, MatchID: "m_hl_6",
	})
	if !unpin.Ok || len(unpin.PinnedHighlights) != 5 {
		t.Fatalf("expected unpin highlight succeeded, got %+v", unpin)
	}
}

func postJSON[T any](t *testing.T, url string, payload any) T {
	t.Helper()
	b, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("POST %s status=%d", url, resp.StatusCode)
	}
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response from %s: %v", url, err)
	}
	return out
}
