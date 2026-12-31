package api

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"jianyun/backend/internal/config"
	"jianyun/backend/internal/model"
	"jianyun/backend/internal/sse"
	"jianyun/backend/internal/storage"
	"jianyun/backend/internal/store"
)

type Server struct {
	cfg     *config.Config
	store   *store.Store
	storage storage.Storage
	broker  *sse.Broker
	router  *gin.Engine
}

func NewServer(cfg *config.Config, st *store.Store, obj storage.Storage, broker *sse.Broker) *Server {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.MaxMultipartMemory = cfg.MaxUploadMB << 20

	s := &Server{
		cfg:     cfg,
		store:   st,
		storage: obj,
		broker:  broker,
		router:  r,
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) registerRoutes() {
	s.router.Use(corsMiddleware())

	v1 := s.router.Group("/api/v1")
	v1.GET("/health", s.handleHealth)

	authed := v1.Group("")
	authed.Use(s.authMiddleware())
	{
		authed.GET("/items", s.handleListItems)
		authed.POST("/items/text", s.handleCreateText)
		authed.POST("/uploads/presign", s.handlePresignUpload)
		authed.POST("/items/file", s.handleFinalizeFile)
		authed.POST("/items/upload", s.handleMultipartUpload)
		authed.GET("/files/:id", s.handleServeFile)
		authed.PATCH("/items/:id/pin", s.handlePinItem)
		authed.DELETE("/items/:id", s.handleDeleteItem)
		authed.GET("/events", s.handleSSE)
	}

	// Optional static web UI serving (when web/dist is built)
	if s.cfg.WebDistDir != "" {
		indexPath := filepath.Join(s.cfg.WebDistDir, "index.html")
		if _, err := os.Stat(indexPath); err == nil {
			s.router.NoRoute(func(c *gin.Context) {
				reqPath := c.Request.URL.Path
				if strings.HasPrefix(reqPath, "/api/") {
					c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
					return
				}
				candidate := filepath.Join(s.cfg.WebDistDir, filepath.Clean(reqPath))
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					c.File(candidate)
					return
				}
				c.File(indexPath)
			})
		}
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-Name")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) extractToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return strings.TrimSpace(c.Query("token"))
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	expected := []byte(s.cfg.APIToken)
	return func(c *gin.Context) {
		got := []byte(s.extractToken(c))
		if len(got) == 0 || subtle.ConstantTimeCompare(got, expected) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid api token"})
			return
		}
		c.Next()
	}
}

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"ok":            true,
		"name":          "jianyun",
		"db":            s.store.Driver(),
		"storage":       s.storage.Mode(),
		"direct_upload": s.storage.Mode() == "s3" && s.cfg.S3DirectUpload,
	})
}

func (s *Server) attachFileURL(c *gin.Context, item *model.Item) {
	if item.FileKey == "" {
		return
	}
	if s.storage.Mode() == "s3" {
		if u, err := s.storage.PresignGet(c.Request.Context(), item.FileKey, item.FileName, false, time.Hour); err == nil {
			item.FileURL = u
			return
		}
	}
	tok := url.QueryEscape(s.extractToken(c))
	item.FileURL = fmt.Sprintf("/api/v1/files/%s?token=%s", item.ID, tok)
}

func (s *Server) handleListItems(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	pinnedOnly := c.Query("pinned") == "1" || c.Query("pinned") == "true"

	items, err := s.store.List(c.Request.Context(), store.ListFilter{
		Query:      c.Query("q"),
		Type:       c.Query("type"),
		PinnedOnly: pinnedOnly,
		Limit:      limit,
		Before:     before,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range items {
		s.attachFileURL(c, &items[i])
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type createTextReq struct {
	Content string `json:"content"`
	Device  string `json:"device"`
}

func (s *Server) handleCreateText(c *gin.Context) {
	var req createTextReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "content is required"})
		return
	}
	device := strings.TrimSpace(req.Device)
	if device == "" {
		device = strings.TrimSpace(c.GetHeader("X-Device-Name"))
	}
	if device == "" {
		device = "Web"
	}

	item := &model.Item{
		ID:        uuid.NewString(),
		Type:      model.ItemTypeText,
		Content:   content,
		Device:    device,
		Pinned:    false,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := s.store.Create(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.broker.Broadcast(model.SSEEvent{Type: "item.created", Data: item})
	c.JSON(http.StatusCreated, item)
}

type presignReq struct {
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

func (s *Server) handlePresignUpload(c *gin.Context) {
	var req presignReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if req.FileSize > s.cfg.MaxUploadMB*1024*1024 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("file exceeds %dMB limit", s.cfg.MaxUploadMB)})
		return
	}
	if s.storage.Mode() != "s3" || !s.cfg.S3DirectUpload {
		c.JSON(http.StatusOK, gin.H{
			"mode":       "multipart",
			"upload_url": "/api/v1/items/upload",
		})
		return
	}

	key := buildObjectKey(s.cfg.S3KeyPrefix, req.FileName)
	uploadURL, err := s.storage.PresignPut(c.Request.Context(), key, req.MimeType, 15*time.Minute)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"mode":       "presigned",
		"upload_url": uploadURL,
		"file_key":   key,
	})
}

type finalizeFileReq struct {
	FileKey  string `json:"file_key"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
	Content  string `json:"content"`
	Device   string `json:"device"`
}

func (s *Server) handleFinalizeFile(c *gin.Context) {
	var req finalizeFileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if req.FileKey == "" || req.FileName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_key and file_name are required"})
		return
	}
	device := strings.TrimSpace(req.Device)
	if device == "" {
		device = "Web"
	}
	itemType := detectItemType(req.MimeType, req.FileName)

	item := &model.Item{
		ID:        uuid.NewString(),
		Type:      itemType,
		Content:   strings.TrimSpace(req.Content),
		FileKey:   req.FileKey,
		FileName:  filepath.Base(req.FileName),
		MimeType:  req.MimeType,
		FileSize:  req.FileSize,
		Device:    device,
		Pinned:    false,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := s.store.Create(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.attachFileURL(c, item)
	s.broker.Broadcast(model.SSEEvent{Type: "item.created", Data: item})
	c.JSON(http.StatusCreated, item)
}

type countingLimitReader struct {
	r     io.Reader
	limit int64
	n     int64
}

var errUploadTooLarge = errors.New("upload exceeds limit")

func (cr *countingLimitReader) Read(p []byte) (int, error) {
	n, err := cr.r.Read(p)
	cr.n += int64(n)
	if cr.n > cr.limit {
		return 0, errUploadTooLarge
	}
	return n, err
}

func (s *Server) handleMultipartUpload(c *gin.Context) {
	mr, err := c.Request.MultipartReader()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "multipart form required"})
		return
	}

	maxBytes := s.cfg.MaxUploadMB * 1024 * 1024
	device := strings.TrimSpace(c.GetHeader("X-Device-Name"))
	content := ""

	var (
		uploaded bool
		key      string
		fileName string
		mimeType string
		fileSize int64
	)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if uploaded {
				_ = s.storage.Delete(c.Request.Context(), key)
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": "read multipart failed: " + err.Error()})
			return
		}

		formName := part.FormName()
		switch formName {
		case "device":
			b, _ := io.ReadAll(io.LimitReader(part, 256))
			if v := strings.TrimSpace(string(b)); v != "" {
				device = v
			}
			_ = part.Close()
		case "content":
			b, _ := io.ReadAll(io.LimitReader(part, 64*1024))
			content = strings.TrimSpace(string(b))
			_ = part.Close()
		case "file":
			fileName = filepath.Base(part.FileName())
			if fileName == "" || fileName == "." {
				fileName = "upload.bin"
			}
			mimeType = part.Header.Get("Content-Type")
			if mimeType == "" || mimeType == "application/octet-stream" {
				if extMime := mime.TypeByExtension(filepath.Ext(fileName)); extMime != "" {
					mimeType = extMime
				} else {
					mimeType = "application/octet-stream"
				}
			}

			key = buildObjectKey(s.cfg.S3KeyPrefix, fileName)
			cr := &countingLimitReader{r: part, limit: maxBytes}
			putErr := s.storage.Put(c.Request.Context(), key, cr, 0, mimeType)
			_ = part.Close()
			if putErr != nil {
				_ = s.storage.Delete(c.Request.Context(), key)
				if errors.Is(putErr, errUploadTooLarge) {
					c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("file exceeds %dMB limit", s.cfg.MaxUploadMB)})
					return
				}
				c.JSON(http.StatusInternalServerError, gin.H{"error": "storage upload failed: " + putErr.Error()})
				return
			}
			fileSize = cr.n
			uploaded = true
		default:
			_ = part.Close()
		}
	}

	if !uploaded {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required"})
		return
	}
	if device == "" {
		device = "Web"
	}

	item := &model.Item{
		ID:        uuid.NewString(),
		Type:      detectItemType(mimeType, fileName),
		Content:   content,
		FileKey:   key,
		FileName:  fileName,
		MimeType:  mimeType,
		FileSize:  fileSize,
		Device:    device,
		Pinned:    false,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := s.store.Create(c.Request.Context(), item); err != nil {
		_ = s.storage.Delete(c.Request.Context(), key)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.attachFileURL(c, item)
	s.broker.Broadcast(model.SSEEvent{Type: "item.created", Data: item})
	c.JSON(http.StatusCreated, item)
}

func (s *Server) handleServeFile(c *gin.Context) {
	id := c.Param("id")
	item, err := s.store.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if item.FileKey == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "item has no file"})
		return
	}

	download := c.Query("download") == "1" || c.Query("download") == "true"
	if s.storage.Mode() == "s3" {
		u, err := s.storage.PresignGet(c.Request.Context(), item.FileKey, item.FileName, download, time.Hour)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Redirect(http.StatusFound, u)
		return
	}

	rc, err := s.storage.Open(c.Request.Context(), item.FileKey)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file missing in storage"})
		return
	}
	defer rc.Close()

	ct := item.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Header("Content-Type", ct)
	c.Header("Cache-Control", "private, max-age=86400")
	if download {
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(item.FileName)))
	}
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

type pinReq struct {
	Pinned bool `json:"pinned"`
}

func (s *Server) handlePinItem(c *gin.Context) {
	id := c.Param("id")
	var req pinReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if err := s.store.SetPinned(c.Request.Context(), id, req.Pinned); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	item, err := s.store.Get(c.Request.Context(), id)
	if err == nil {
		s.attachFileURL(c, item)
		s.broker.Broadcast(model.SSEEvent{Type: "item.updated", Data: item})
		c.JSON(http.StatusOK, item)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "pinned": req.Pinned})
}

func (s *Server) handleDeleteItem(c *gin.Context) {
	id := c.Param("id")
	item, err := s.store.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := s.store.Delete(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if item.FileKey != "" {
		_ = s.storage.Delete(c.Request.Context(), item.FileKey)
	}
	s.broker.Broadcast(model.SSEEvent{Type: "item.deleted", Data: gin.H{"id": id}})
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (s *Server) handleSSE(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch := s.broker.Subscribe()
	defer s.broker.Unsubscribe(ch)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}

	_, _ = fmt.Fprintf(c.Writer, "event: connected\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprintf(c.Writer, ": ping\n\n")
			flusher.Flush()
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", msg)
			flusher.Flush()
		}
	}
}

func buildObjectKey(prefix, fileName string) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	if len(ext) > 16 {
		ext = ""
	}
	now := time.Now().UTC()
	rel := fmt.Sprintf("%04d/%02d/%s%s", now.Year(), now.Month(), uuid.NewString(), ext)
	if prefix != "" {
		return prefix + "/" + rel
	}
	return rel
}

func detectItemType(mimeType, fileName string) model.ItemType {
	mt := strings.ToLower(mimeType)
	if strings.HasPrefix(mt, "image/") {
		return model.ItemTypeImage
	}
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".heic", ".svg":
		return model.ItemTypeImage
	}
	return model.ItemTypeFile
}
