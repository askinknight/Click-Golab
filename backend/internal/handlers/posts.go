package handlers

import (
	"strconv"
	"strings"

	"blogapi/internal/models"
	"blogapi/internal/observability"
	"blogapi/internal/store"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
)

type PostHandler struct {
	store *store.Store
}

var postLogger = observability.Logger("blog-content-service")

func NewPostHandler(store *store.Store) *PostHandler {
	return &PostHandler{store: store}
}

func (h *PostHandler) List(c *fiber.Ctx) error {
	page, limit := parsePagination(c)
	authorID, _ := strconv.ParseInt(c.Query("author_id"), 10, 64)

	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"blog-content-service",
		"list-posts",
		attribute.Int("pagination.page", page),
		attribute.Int("pagination.limit", limit),
		attribute.Int64("author.id", authorID),
	)
	defer span.End()
	c.SetUserContext(ctx)

	filters := models.PostFilters{
		Page:     page,
		Limit:    limit,
		Search:   strings.TrimSpace(c.Query("search")),
		Status:   strings.TrimSpace(c.Query("status")),
		AuthorID: authorID,
	}

	postLogger.InfoContext(ctx, "post feed query started", slogAttrs(ctx,
		attribute.String("search.query", filters.Search),
		attribute.String("post.status", filters.Status),
		attribute.Int64("author.id", filters.AuthorID),
	)...)

	posts, total, err := h.store.ListPosts(ctx, filters)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post feed query failed", slogAttrs(ctx)...)
		return writeError(c, fiber.StatusInternalServerError, "failed to list posts")
	}

	postLogger.InfoContext(ctx, "post feed page prepared", slogAttrs(ctx,
		attribute.Int("posts.returned", len(posts)),
		attribute.Int("posts.total", total),
	)...)

	return c.JSON(fiber.Map{
		"data": posts,
		"meta": fiber.Map{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"page_count": calcPageCount(total, limit),
		},
	})
}

func (h *PostHandler) GetByID(c *fiber.Ctx) error {
	postID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || postID < 1 {
		return writeError(c, fiber.StatusBadRequest, "invalid post id")
	}

	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"blog-content-service",
		"get-post",
		attribute.Int64("post.id", postID),
	)
	defer span.End()
	c.SetUserContext(ctx)

	post, err := h.store.GetPostByID(ctx, postID)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post lookup failed", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to load post")
	}
	if post == nil {
		postLogger.WarnContext(ctx, "post lookup returned no document", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusNotFound, "post not found")
	}

	postLogger.InfoContext(ctx, "post detail loaded", slogAttrs(ctx,
		attribute.Int64("post.id", postID),
		attribute.Int64("author.id", post.Author.ID),
	)...)

	return c.JSON(fiber.Map{"data": post})
}

func (h *PostHandler) Create(c *fiber.Ctx) error {
	user := getAuthUser(c)
	if user == nil {
		return writeError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"blog-content-service",
		"create-post",
		attribute.Int64("author.id", user.ID),
	)
	defer span.End()
	c.SetUserContext(ctx)

	var req models.CreatePostRequest
	if err := c.BodyParser(&req); err != nil {
		observability.RecordSpanError(span, err)
		postLogger.WarnContext(ctx, "post creation payload could not be parsed", slogAttrs(ctx, attribute.Int64("author.id", user.ID))...)
		return writeError(c, fiber.StatusBadRequest, "invalid json body")
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Excerpt = strings.TrimSpace(req.Excerpt)
	req.Content = strings.TrimSpace(req.Content)
	req.Status = strings.TrimSpace(req.Status)

	if req.Title == "" || req.Content == "" {
		postLogger.WarnContext(ctx, "post creation rejected because required fields were empty", slogAttrs(ctx, attribute.Int64("author.id", user.ID))...)
		return writeError(c, fiber.StatusBadRequest, "title and content are required")
	}

	postLogger.InfoContext(ctx, "post creation workflow started", slogAttrs(ctx,
		attribute.Int64("author.id", user.ID),
		attribute.String("post.status", req.Status),
		attribute.String("post.title", req.Title),
	)...)

	post, err := h.store.CreatePost(ctx, user.ID, req)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post creation failed during persistence", slogAttrs(ctx, attribute.Int64("author.id", user.ID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to create post")
	}

	postLogger.InfoContext(ctx, "post creation completed", slogAttrs(ctx,
		attribute.Int64("post.id", post.ID),
		attribute.Int64("author.id", post.Author.ID),
		attribute.String("post.status", post.Status),
	)...)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": post})
}

func (h *PostHandler) Update(c *fiber.Ctx) error {
	user := getAuthUser(c)
	if user == nil {
		return writeError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	postID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || postID < 1 {
		return writeError(c, fiber.StatusBadRequest, "invalid post id")
	}

	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"blog-content-service",
		"update-post",
		attribute.Int64("post.id", postID),
		attribute.Int64("actor.id", user.ID),
	)
	defer span.End()
	c.SetUserContext(ctx)

	current, err := h.store.GetPostByID(ctx, postID)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post update failed while loading current state", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to load post")
	}
	if current == nil {
		postLogger.WarnContext(ctx, "post update skipped because document was missing", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusNotFound, "post not found")
	}
	if user.Role != "admin" && current.Author.ID != user.ID {
		postLogger.WarnContext(ctx, "post update rejected because actor is not owner", slogAttrs(ctx,
			attribute.Int64("post.id", postID),
			attribute.Int64("actor.id", user.ID),
			attribute.Int64("owner.id", current.Author.ID),
		)...)
		return writeError(c, fiber.StatusForbidden, "you can update only your own posts")
	}

	var req models.UpdatePostRequest
	if err := c.BodyParser(&req); err != nil {
		observability.RecordSpanError(span, err)
		postLogger.WarnContext(ctx, "post update payload could not be parsed", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusBadRequest, "invalid json body")
	}

	merged := models.CreatePostRequest{
		Title:   current.Title,
		Excerpt: current.Excerpt,
		Content: current.Content,
		Status:  current.Status,
	}

	if req.Title != nil {
		merged.Title = normalizeOptionalText(req.Title)
	}
	if req.Excerpt != nil {
		merged.Excerpt = normalizeOptionalText(req.Excerpt)
	}
	if req.Content != nil {
		merged.Content = normalizeOptionalText(req.Content)
	}
	if req.Status != nil {
		merged.Status = normalizeOptionalText(req.Status)
	}

	if merged.Title == "" || merged.Content == "" {
		postLogger.WarnContext(ctx, "post update rejected because required fields were blank", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusBadRequest, "title and content are required")
	}

	post, err := h.store.UpdatePost(ctx, postID, merged)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post update failed during persistence", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to update post")
	}

	postLogger.InfoContext(ctx, "post update completed", slogAttrs(ctx,
		attribute.Int64("post.id", post.ID),
		attribute.Int64("actor.id", user.ID),
		attribute.String("post.status", post.Status),
	)...)

	return c.JSON(fiber.Map{"data": post})
}

func (h *PostHandler) Delete(c *fiber.Ctx) error {
	user := getAuthUser(c)
	if user == nil {
		return writeError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	postID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || postID < 1 {
		return writeError(c, fiber.StatusBadRequest, "invalid post id")
	}

	ctx, span := observability.StartLogicalServiceSpan(
		c.UserContext(),
		handlerTracer,
		"blog-content-service",
		"delete-post",
		attribute.Int64("post.id", postID),
		attribute.Int64("actor.id", user.ID),
	)
	defer span.End()
	c.SetUserContext(ctx)

	post, err := h.store.GetPostByID(ctx, postID)
	if err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post deletion failed while loading current state", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to load post")
	}
	if post == nil {
		postLogger.WarnContext(ctx, "post deletion skipped because document was missing", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusNotFound, "post not found")
	}
	if user.Role != "admin" && post.Author.ID != user.ID {
		postLogger.WarnContext(ctx, "post deletion rejected because actor is not owner", slogAttrs(ctx,
			attribute.Int64("post.id", postID),
			attribute.Int64("actor.id", user.ID),
			attribute.Int64("owner.id", post.Author.ID),
		)...)
		return writeError(c, fiber.StatusForbidden, "you can delete only your own posts")
	}

	if err := h.store.DeletePost(ctx, postID); err != nil {
		observability.RecordSpanError(span, err)
		postLogger.ErrorContext(ctx, "post deletion failed during persistence", slogAttrs(ctx, attribute.Int64("post.id", postID))...)
		return writeError(c, fiber.StatusInternalServerError, "failed to delete post")
	}

	postLogger.InfoContext(ctx, "post deletion completed", slogAttrs(ctx,
		attribute.Int64("post.id", postID),
		attribute.Int64("actor.id", user.ID),
	)...)

	return c.SendStatus(fiber.StatusNoContent)
}
