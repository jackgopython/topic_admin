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

	"topic_admin/config"
	"topic_admin/handler"
	"topic_admin/repository"
)

func main() {
	cfg := config.LoadConfig()

	// 启动期校验关键配置：JWT_SECRET 必须显式提供，避免使用弱默认值
	if err := cfg.Validate(); err != nil {
		log.Fatal("配置校验失败: ", err)
	}

	db, err := config.InitDB(cfg)
	if err != nil {
		log.Fatal("数据库初始化失败: ", err)
	}
	defer db.Close()

	jwtSecret := []byte(cfg.JWTSecret)

	topicRepo := repository.NewSubjectTopicRepository(db)
	tagRepo := repository.NewTagRepository(db)
	topicHandler := handler.NewSubjectTopicHandler(topicRepo, tagRepo)

	// 初始化单题入库处理器
	uploadHandler := handler.NewUploadHandler(topicRepo, tagRepo)

	// 初始化标签处理器
	tagHandler := handler.NewTagHandler(tagRepo, topicRepo)

	// 初始化批量导入处理器
	batchImportHandler := handler.NewBatchImportHandler(topicRepo, tagRepo)

	// 初始化用户仓储和处理器
	userRepo := repository.NewUserRepository(db)
	userHandler := handler.NewUserHandler(userRepo, cfg.JWTSecret)

	// 创建路由多路复用器
	mux := http.NewServeMux()

	// 按 IP 限流：登录防暴力破解；注册公开且 bcrypt 开销大
	// 注：阈值按"学校/家庭共用出口 IP"放宽设置，只拦截明显的滥用（有意为之）
	loginLimiter := handler.NewRateLimiter(20, time.Minute)
	registerLimiter := handler.NewRateLimiter(20, time.Hour)

	// 公开路由
	mux.HandleFunc("/api/register", handler.RateLimitMiddleware(registerLimiter, userHandler.Register))
	mux.HandleFunc("/api/login", handler.RateLimitMiddleware(loginLimiter, userHandler.Login))

	// 认证保护路由：所有题目/标签的查询和写入都要求登录
	mux.HandleFunc("/api/confirm", handler.AuthMiddleware(jwtSecret, uploadHandler.Confirm))
	mux.HandleFunc("/api/batch-import/preview", handler.AuthMiddleware(jwtSecret, batchImportHandler.Preview))
	mux.HandleFunc("/api/batch-import/confirm", handler.AuthMiddleware(jwtSecret, batchImportHandler.Confirm))
	mux.HandleFunc("/api/problems", handler.AuthMiddleware(jwtSecret, topicHandler.ProblemsJSON))
	mux.HandleFunc("/api/problems/", handler.AuthMiddleware(jwtSecret, func(w http.ResponseWriter, r *http.Request) {
		// 路由分发：批量改状态 /api/problems/batch/right 优先匹配
		if r.URL.Path == "/api/problems/batch/right" {
			topicHandler.BatchUpdateRight(w, r)
			return
		}
		// /api/problems/{id}/tags 交给 TagHandler
		if strings.HasSuffix(r.URL.Path, "/tags") {
			tagHandler.HandleProblemTags(w, r)
			return
		}
		topicHandler.HandleProblem(w, r)
	}))
	mux.HandleFunc("/api/tags", handler.AuthMiddleware(jwtSecret, tagHandler.HandleTags))
	mux.HandleFunc("/api/tags/stats", handler.AuthMiddleware(jwtSecret, tagHandler.HandleTagStats))
	mux.HandleFunc("/api/tags/", handler.AuthMiddleware(jwtSecret, tagHandler.HandleTagDelete))

	// 用户模块受保护路由
	mux.HandleFunc("/api/user/profile", handler.AuthMiddleware(jwtSecret, userHandler.Profile))
	mux.HandleFunc("/api/user/password", handler.AuthMiddleware(jwtSecret, userHandler.ChangePassword))

	// 健康检查端点（公开）
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := db.Ping(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			if _, werr := w.Write([]byte(`{"status":"unhealthy","db":"disconnected"}`)); werr != nil {
				log.Printf("健康检查响应写入失败: %v", werr)
			}
			return
		}
		if _, werr := w.Write([]byte(`{"status":"healthy","db":"connected"}`)); werr != nil {
			log.Printf("健康检查响应写入失败: %v", werr)
		}
	})

	// 静态文件服务
	// 注：强制 no-cache，否则浏览器会启发式缓存旧版 auth.js，
	// 导致新页面调用新增的全局函数时报 "is not defined"（有意为之）
	staticFS := http.StripPrefix("/static/", http.FileServer(http.Dir("static")))
	mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		staticFS.ServeHTTP(w, r)
	}))

	// 根路径重定向到登录页
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/static/upload.html", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           securityHeaders(logMiddleware(mux)),
		ReadHeaderTimeout: 10 * time.Second,
		// 提交含 Base64 图片的题目需要较长读取时间
		ReadTimeout: 60 * time.Second,
		// 批量导入大段 HTML 时写库耗时较长，留足余量
		WriteTimeout: 90 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 监听退出信号，收到后优雅关闭：停止接收新连接并等待在途请求完成
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("服务器启动，监听端口 :%s", cfg.ServerPort)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		// ListenAndServe 只会在启动失败（如端口占用）时走到这里，需以非零码退出
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("关闭数据库连接失败: %v", closeErr)
		}
		log.Fatalf("服务器异常退出: %v", err)
	case <-ctx.Done():
		log.Println("收到退出信号，正在关闭服务器…")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("服务器关闭超时: %v", err)
	}
}

// securityHeaders 安全响应头中间件
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// statusWriter 包装 ResponseWriter 以捕获状态码
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// logMiddleware 请求日志中间件，记录方法、路径、状态码和耗时（跳过静态文件）
func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 静态文件不记录日志，减少噪音
		if strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start))
	})
}
