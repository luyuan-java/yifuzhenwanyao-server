package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/httpapi"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/service"
)

func main() {
	addr := envOr("YIFU_PLATFORM_ADDR", ":18081")
	sharedSecret := envOr("YIFU_BATTLE_SHARED_SECRET", "yifu-dev-shared-secret-change-in-prod")
	battleHTTP := envOr("YIFU_BATTLE_HTTP_URL", "http://127.0.0.1:18082")
	battleWS := envOr("YIFU_BATTLE_WS_URL", "ws://127.0.0.1:18082")
	publicBase := envOr("YIFU_PLATFORM_PUBLIC_URL", "http://127.0.0.1:18081")
	corsOrigin := envOr("YIFU_CORS_ORIGIN", "*")
	dataFile := envOr("YIFU_DATA_FILE", "../../.local-data/yifu_platform_state.json")
	paymentSecret := os.Getenv("YIFU_PAYMENT_WEBHOOK_SECRET")
	// 合规红线：激励视频默认首审关闭，仅当服务端显式开启时才开放小游戏/移动自愿观影入口
	rewardedAdEnabled := strings.EqualFold(os.Getenv("YIFU_REWARDED_AD_ENABLED"), "true")

	svc, err := service.NewPlatformService(service.Config{
		BattleHTTPBaseURL:     battleHTTP,
		BattleWSBaseURL:       battleWS,
		PlatformPublicBaseURL: publicBase,
		SharedSecret:          sharedSecret,
		PaymentWebhookSecret:  paymentSecret,
		DataFilePath:          dataFile,
		RewardedAdSlotEnabled: rewardedAdEnabled,
	})
	if err != nil {
		log.Fatalf("platform service init failed (compliance guardrail): %v", err)
	}

	api := httpapi.NewServer(svc, sharedSecret, corsOrigin)
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("yifuzhenwanyao platform server listening on %s (rewardedAdEnabled=%v)", addr, rewardedAdEnabled)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("platform server failed: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Printf("shutting down platform server")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
