package repository

import (
	"context"
	"fmt"

	"github.com/sudoth/grpc/internal/models"
	"gorm.io/gorm"
)

type PostgresRepository struct {
	db *gorm.DB
}

func NewPostgresRepository(db *gorm.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// GetPosts возвращает список постов с пагинацией
func (r *PostgresRepository) GetPosts(ctx context.Context, limit, offset int) ([]models.Post, error) {
	var posts []models.Post

	result := r.db.WithContext(ctx).
		Preload("Author").
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&posts)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get posts: %w", result.Error)
	}

	return posts, nil
}

// GetPostByID возвращает пост по ID
func (r *PostgresRepository) GetPostByID(ctx context.Context, id string) (*models.Post, error) {
	var post models.Post

	result := r.db.WithContext(ctx).
		Preload("Author").
		Where("id = ?", id).
		First(&post)

	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("post with id %s not found", id)
		}
		return nil, fmt.Errorf("failed to get post: %w", result.Error)
	}

	return &post, nil
}

// CreatePost создает новый пост
func (r *PostgresRepository) CreatePost(ctx context.Context, post *models.Post) error {
	// Сначала проверяем существование автора
	var author models.Author
	if err := r.db.WithContext(ctx).Where("id = ?", post.AuthorID).First(&author).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Автор не существует, создаем нового
			newAuthor := &models.Author{
				ID:        post.AuthorID,
				Nickname:  "user-" + post.AuthorID,
				AvatarURL: "https://avatarochki.gov/150?img=13",
			}
			if err := r.CreateAuthor(ctx, newAuthor); err != nil {
				return fmt.Errorf("failed to create author: %w", err)
			}
		} else {
			return fmt.Errorf("failed to check author existence: %w", err)
		}
	}

	result := r.db.WithContext(ctx).Create(post)
	if result.Error != nil {
		return fmt.Errorf("failed to create post: %w", result.Error)
	}

	return nil
}

// UpdatePost обновляет существующий пост
func (r *PostgresRepository) UpdatePost(ctx context.Context, post *models.Post) error {
	// Сначала проверяем существование поста
	var existingPost models.Post
	result := r.db.WithContext(ctx).Where("id = ?", post.ID).First(&existingPost)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return fmt.Errorf("post with id %s not found", post.ID)
		}
		return fmt.Errorf("failed to find post: %w", result.Error)
	}

	// Обновляем только body и updated_at
	result = r.db.WithContext(ctx).Model(&existingPost).Updates(map[string]interface{}{
		"body":       post.Body,
		"updated_at": post.UpdatedAt,
	})

	if result.Error != nil {
		return fmt.Errorf("failed to update post: %w", result.Error)
	}

	return nil
}

// DeletePost удаляет пост по ID
func (r *PostgresRepository) DeletePost(ctx context.Context, id string) error {
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&models.Post{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete post: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("post with id %s not found", id)
	}

	return nil
}

// GetAuthorByID возвращает автора по ID
func (r *PostgresRepository) GetAuthorByID(ctx context.Context, id string) (*models.Author, error) {
	var author models.Author

	result := r.db.WithContext(ctx).Where("id = ?", id).First(&author)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("author with id %s not found", id)
		}
		return nil, fmt.Errorf("failed to get author: %w", result.Error)
	}

	return &author, nil
}

// CreateAuthor создает нового автора
func (r *PostgresRepository) CreateAuthor(ctx context.Context, author *models.Author) error {
	result := r.db.WithContext(ctx).Create(author)
	if result.Error != nil {
		return fmt.Errorf("failed to create author: %w", result.Error)
	}

	return nil
}

// GetOrCreateAuthor получает автора по ID или создает нового, если не существует
func (r *PostgresRepository) GetOrCreateAuthor(ctx context.Context, userID, nickname, avatarURL string) (*models.Author, error) {
	author, err := r.GetAuthorByID(ctx, userID)
	if err == nil {
		return author, nil
	}

	// Если автор не найден, создаем нового, как бы анонимного пользователя
	newAuthor := &models.Author{
		ID:        userID,
		Nickname:  nickname,
		AvatarURL: avatarURL,
	}

	if err := r.CreateAuthor(ctx, newAuthor); err != nil {
		return nil, err
	}

	return newAuthor, nil
}

// GetPostsByAuthor возвращает посты конкретного автора
func (r *PostgresRepository) GetPostsByAuthor(ctx context.Context, authorID string, limit, offset int) ([]models.Post, error) {
	var posts []models.Post

	result := r.db.WithContext(ctx).
		Preload("Author").
		Where("author_id = ?", authorID).
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&posts)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get posts by author: %w", result.Error)
	}

	return posts, nil
}

// GetPostsCount возвращает общее количество постов
func (r *PostgresRepository) GetPostsCount(ctx context.Context) (int64, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&models.Post{}).Count(&count)
	if result.Error != nil {
		return 0, fmt.Errorf("failed to count posts: %w", result.Error)
	}
	return count, nil
}

// GetPostsCountByAuthor возвращает количество постов автора
func (r *PostgresRepository) GetPostsCountByAuthor(ctx context.Context, authorID string) (int64, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&models.Post{}).Where("author_id = ?", authorID).Count(&count)
	if result.Error != nil {
		return 0, fmt.Errorf("failed to count author posts: %w", result.Error)
	}
	return count, nil
}
