package repositories

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"go_pan/internal/model"

	"github.com/rs/xid"
	"gorm.io/gorm"
)

type FileRepository interface {
	GetMyFiles(ctx context.Context, ownerID, parentID string, pageNumber, limit int) (*FileListPage, error)
	SaveFile(ctx context.Context, file *model.GoPanFile, content *model.FileContent) error
	GetMyFileById(ctx context.Context, ownerID, fileId string) (*model.GoPanFile, error)
	GetContentByHash(ctx context.Context, fileHash string) (*model.FileContent, error)
	SaveFileWithExistingContent(ctx context.Context, file *model.GoPanFile, contentID string) error
}

const (
	MaxFileListLimit = 100 // 文件列表单页最大条数。
)

var ErrInvalidFileListPage = errors.New("invalid file list page")

var ErrFileContentNotFound = errors.New("file content not found")

type FileListPage struct {
	Files   []model.GoPanFile `json:"files"`
	HasMore bool              `json:"has_more"`
}

type fileRepo struct {
	db *gorm.DB
}

func NewFileRepo(db *gorm.DB) FileRepository {
	return &fileRepo{
		db: db,
	}
}

func (r *fileRepo) GetMyFiles(ctx context.Context, ownerID, parentID string, pageNumber, limit int) (*FileListPage, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	offset, err := calculateFileListOffset(pageNumber, limit)
	if err != nil {
		return nil, err
	}

	query := gorm.G[model.GoPanFile](r.db).
		Where("owner_id = ? AND file_status = ? AND deleted_time IS NULL", ownerID, model.FileStatusNormal)
	if parentID == "" {
		query = query.Where("parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", parentID)
	}
	files, err := query.
		Order("updated_time DESC, name ASC, fid ASC").
		Offset(offset).
		Limit(limit + 1).
		Find(ctx)
	if err != nil {
		return nil, err
	}

	page := &FileListPage{Files: files}
	if len(files) > limit {
		page.Files = files[:limit]
		page.HasMore = true
	}
	if page.Files == nil {
		page.Files = []model.GoPanFile{}
	}
	return page, nil
}

// SaveFile atomically inserts a logical file and its physical content record.
func (r *fileRepo) SaveFile(ctx context.Context, file *model.GoPanFile, content *model.FileContent) error {
	if ctx == nil ||
		file == nil ||
		content == nil ||
		strings.TrimSpace(file.OwnerID) == "" ||
		strings.TrimSpace(file.Name) == "" ||
		strings.TrimSpace(content.FileHash) == "" ||
		strings.TrimSpace(content.StorageType) == "" ||
		strings.TrimSpace(content.ObjectKey) == "" ||
		(file.FileType != 0 && file.FileType != model.FileTypeFile) {
		return errors.New("SaveFile param error")
	}

	now := time.Now().UnixMilli()
	if file.FID == "" {
		file.FID = xid.New().String()
	}
	if file.FileKey == "" {
		file.FileKey = xid.New().String()
	}
	file.FileType = model.FileTypeFile
	file.FileStatus = model.FileStatusNormal
	if file.Version == 0 {
		file.Version = 1
	}
	if file.CreatedTime == 0 {
		file.CreatedTime = now
	}
	if file.UpdatedTime == 0 {
		file.UpdatedTime = file.CreatedTime
	}

	if content.ID == "" {
		content.ID = xid.New().String()
	}
	content.RefCount = 1
	if content.CreatedTime == 0 {
		content.CreatedTime = now
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := gorm.G[model.FileContent](tx).Create(ctx, content); err != nil {
			return fmt.Errorf("save file content: %w", err)
		}
		file.ContentID = content.ID

		if err := gorm.G[model.GoPanFile](tx).Create(ctx, file); err != nil {
			return fmt.Errorf("save logical file: %w", err)
		}
		return nil
	})
}

func calculateFileListOffset(pageNumber, limit int) (int, error) {
	if pageNumber < 1 || limit < 1 || limit > MaxFileListLimit {
		return 0, ErrInvalidFileListPage
	}
	if pageNumber-1 > math.MaxInt/limit {
		return 0, ErrInvalidFileListPage
	}
	return (pageNumber - 1) * limit, nil
}

// GetContentByHash 按文件哈希查询物理内容记录，不存在时返回 nil。
func (r *fileRepo) GetContentByHash(ctx context.Context, fileHash string) (*model.FileContent, error) {
	if ctx == nil || strings.TrimSpace(fileHash) == "" {
		return nil, errors.New("GetContentByHash param error")
	}
	content, err := gorm.G[model.FileContent](r.db).Where("file_hash = ?", fileHash).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get file content by hash: %w", err)
	}
	return &content, nil
}

// SaveFileWithExistingContent 插入一条引用已有物理内容的逻辑文件记录，
// 并在同一事务中把该内容的 ref_count 加 1。
func (r *fileRepo) SaveFileWithExistingContent(ctx context.Context, file *model.GoPanFile, contentID string) error {
	if ctx == nil ||
		file == nil ||
		strings.TrimSpace(file.OwnerID) == "" ||
		strings.TrimSpace(file.Name) == "" ||
		strings.TrimSpace(contentID) == "" {
		return errors.New("SaveFileWithExistingContent param error")
	}

	now := time.Now().UnixMilli()
	if file.FID == "" {
		file.FID = xid.New().String()
	}
	if file.FileKey == "" {
		file.FileKey = xid.New().String()
	}
	file.ContentID = contentID
	file.FileType = model.FileTypeFile
	file.FileStatus = model.FileStatusNormal
	if file.Version == 0 {
		file.Version = 1
	}
	if file.CreatedTime == 0 {
		file.CreatedTime = now
	}
	if file.UpdatedTime == 0 {
		file.UpdatedTime = file.CreatedTime
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rowsAffected, err := gorm.G[model.FileContent](tx).
			Where("id = ?", contentID).
			Update(ctx, "ref_count", gorm.Expr("ref_count + 1"))
		if err != nil {
			return fmt.Errorf("increment file content ref count: %w", err)
		}
		if rowsAffected == 0 {
			return ErrFileContentNotFound
		}
		if err := gorm.G[model.GoPanFile](tx).Create(ctx, file); err != nil {
			return fmt.Errorf("save logical file: %w", err)
		}
		return nil
	})
}

func (fr *fileRepo) GetMyFileById(ctx context.Context, ownerID, fileId string) (*model.GoPanFile, error) {
	result, err := gorm.G[model.GoPanFile](fr.db).Where("fid=? and owner_id=? and file_type=2", fileId, ownerID).First(ctx)
	if err != nil {
		return nil, nil
	}
	fileContent, err := gorm.G[model.FileContent](fr.db).Where("id=?", result.ContentID).First(ctx)
	result.FileContent = &fileContent
	if err != nil {
		return nil, nil
	}
	return &result, nil
}
