package services

import (
	"context"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go_pan/internal/models"
	"go_pan/internal/repositories"

	"github.com/rs/xid"
)

type FileService interface {
	UploadFileChunk(ctx context.Context, reader *multipart.Reader, uid string) models.CommonResult
	BeforeUploadFile(ctx context.Context, uid string, req models.BeforeUploadFileRequest) models.CommonResult
	GetMyFiles(ctx context.Context, ownerID, parentID string, pageNumber, limit int) models.CommonResult
	DownLoadMyFile(ctx context.Context, ownerID, fid string) models.CommonResult
}
type fileService struct {
	fileRepo   repositories.FileRepository
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
}

const TMP_PATH = "/gopan/upload/tmp/"
const FILE_PATH = "/gopan/upload/files/"

func NewFileService(fileRepo repositories.FileRepository) (FileService, error) {
	privateKey, publicKey, err := loadKeysFromEnv()
	if err != nil {
		return nil, err
	}
	return &fileService{
		fileRepo:   fileRepo,
		privateKey: privateKey,
		publicKey:  publicKey,
	}, nil
}

func (f *fileService) GetMyFiles(ctx context.Context, ownerID, parentID string, pageNumber, limit int) models.CommonResult {
	if strings.TrimSpace(ownerID) == "" ||
		limit < 1 ||
		limit > repositories.MaxFileListLimit {
		return models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		}
	}

	page, err := f.fileRepo.GetMyFiles(ctx, ownerID, parentID, pageNumber, limit)
	if err != nil {
		if errors.Is(err, repositories.ErrInvalidFileListPage) {
			return models.CommonResult{
				Code: models.CodeInvalidParams,
				Msg:  models.CodeInvalidParams.Message(),
			}
		}
		slog.Error("fileService.GetMyFiles", "error", err)
		return models.CommonResult{
			Code: models.CodeServerError,
			Msg:  models.CodeServerError.Message(),
		}
	}
	return models.CommonResult{
		Code: models.CodeSuccess,
		Msg:  models.CodeSuccess.Message(),
		Data: page,
	}
}

// UploadFileChunk stores a received chunk and merges the file after all chunks arrive.
func (fs *fileService) UploadFileChunk(ctx context.Context, reader *multipart.Reader, uid string) models.CommonResult {
	invalidParams := func() models.CommonResult {
		return models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		}
	}
	uploadFailed := func() models.CommonResult {
		return models.CommonResult{
			Code: models.CodeFileUploadFail,
			Msg:  models.CodeFileUploadFail.Message(),
		}
	}
	if reader == nil {
		err := errors.New("multipart reader must not be nil")
		slog.Error("fileService.UploadFileChunk", "uid", uid, "error", err)
		return invalidParams()
	}

	var uploadId string
	var fileName string
	var chunkIndex int
	var tmpPath string
	var hasChunkIndex bool
	var hasFilePart bool

	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			slog.Error("fileService.UploadFileChunk.NextPart", "upload_id", uploadId, "uid", uid, "error", err)
			return invalidParams()
		}

		if part.FileName() == "" {
			value, readErr := io.ReadAll(part)
			closeErr := part.Close()
			if readErr != nil || closeErr != nil {
				slog.Error("fileService.UploadFileChunk.ProcessField", "upload_id", uploadId, "field", part.FormName(), "error", errors.Join(readErr, closeErr))
				return invalidParams()
			}
			fieldName := part.FormName()
			switch fieldName {
			case "upload_id":
				uploadId = string(value)
			case "file_name":
				rawFileName := strings.TrimSpace(string(value))
				if rawFileName == "" {
					err := errors.New("file_name must not be empty")
					slog.Error("fileService.UploadFileChunk", "upload_id", uploadId, "error", err)
					return invalidParams()
				}
				fileName = filepath.Base(rawFileName)
			case "chunk_index":
				parsedChunkIndex, parseErr := strconv.Atoi(string(value))
				if parseErr != nil || parsedChunkIndex < 0 {
					slog.Error("fileService.UploadFileChunk", "upload_id", uploadId, "error", "invalid chunk_index")
					return invalidParams()
				}
				chunkIndex = parsedChunkIndex
				hasChunkIndex = true
			default:
			}
		} else {
			if uploadId == "" || filepath.Base(uploadId) != uploadId || uploadId == "." || uploadId == ".." ||
				fileName == "" || !hasChunkIndex || hasFilePart {
				err := errors.New("upload metadata must precede exactly one file part")
				closeErr := part.Close()
				slog.Error("fileService.UploadFileChunk", "upload_id", uploadId, "file_name", fileName, "chunk_index", chunkIndex, "error", errors.Join(err, closeErr))
				return invalidParams()
			}

			tmpPath = filepath.Join(TMP_PATH, uploadId)
			infoPath := filepath.Join(tmpPath, "info")
			infoFile, err := os.ReadFile(infoPath)
			if err != nil {
				closeErr := part.Close()
				slog.Error("fileService.UploadFileChunk.ReadInfo", "upload_id", uploadId, "path", infoPath, "error", errors.Join(err, closeErr))
				return uploadFailed()
			}
			var fi models.BeforeUploadFileRequest
			if err = json.Unmarshal(infoFile, &fi); err != nil {
				closeErr := part.Close()
				slog.Error("fileService.UploadFileChunk.UnmarshalInfo", "upload_id", uploadId, "path", infoPath, "error", errors.Join(err, closeErr))
				return uploadFailed()
			}
			if fi.ChunkSize <= 0 ||
				fi.FileSize < 0 ||
				fi.ChunkCount <= 0 ||
				fi.FileName != fileName ||
				chunkIndex >= fi.ChunkCount {
				err := errors.New("chunk metadata does not match upload info")
				closeErr := part.Close()
				slog.Error("fileService.UploadFileChunk", "upload_id", uploadId, "file_name", fileName, "chunk_index", chunkIndex, "error", errors.Join(err, closeErr))
				return invalidParams()
			}

			begin := int64(chunkIndex) * int64(fi.ChunkSize)
			length := int64(fi.ChunkSize)
			if remaining := fi.FileSize - begin; remaining < length {
				length = remaining
			}
			dstTmpFile := getTmpFileDst(uploadId, fileName)
			tmpFile, err := os.OpenFile(dstTmpFile, os.O_CREATE|os.O_RDWR, 0644)
			if err != nil {
				closeErr := part.Close()
				slog.Error("fileService.UploadFileChunk.OpenTempFile", "upload_id", uploadId, "file_name", fileName, "chunk_index", chunkIndex, "path", dstTmpFile, "error", errors.Join(err, closeErr))
				return uploadFailed()
			}
			w := io.NewOffsetWriter(tmpFile, begin)
			nw, err := io.CopyN(w, part, length)
			tmpCloseErr := tmpFile.Close()
			partCloseErr := part.Close()
			writeErr := errors.Join(err, tmpCloseErr, partCloseErr)
			if nw != length {
				writeErr = errors.Join(writeErr, io.ErrShortWrite)
			}
			if writeErr != nil {
				slog.Error("fileService.UploadFileChunk.WriteChunk", "upload_id", uploadId, "file_name", fileName, "chunk_index", chunkIndex, "path", dstTmpFile, "error", writeErr)
				return uploadFailed()
			}

			countPath := filepath.Join(tmpPath, "parts")
			if err := recordChunkDone(countPath, chunkIndex); err != nil {
				slog.Error("fileService.UploadFileChunk.RecordChunk", "upload_id", uploadId, "chunk_index", chunkIndex, "path", countPath, "error", err)
				return uploadFailed()
			}

			hasFilePart = true
		}
	}

	if !hasFilePart {
		err := errors.New("multipart request does not contain a file part")
		slog.Error("fileService.UploadFileChunk", "upload_id", uploadId, "file_name", fileName, "error", err)
		return invalidParams()
	}

	needMerge, err := checkNeedMergeAndVerify(tmpPath)
	if err != nil {
		slog.Error("fileService.UploadFileChunk.CheckMerge", "upload_id", uploadId, "tmp_path", tmpPath, "error", err)
		return uploadFailed()
	}
	if needMerge {
		lockPath := filepath.Join(tmpPath, uploadId+".merge.lock")
		locked, err := tryMergeLock(lockPath)
		if err != nil {
			slog.Error("fileService.UploadFileChunk.TryMergeLock", "upload_id", uploadId, "path", lockPath, "error", err)
			return uploadFailed()
		}
		if !locked {
			slog.Info("fileService.UploadFileChunk.MergeAlreadyRunning", "upload_id", uploadId)
			return models.CommonResult{Code: models.CodeSuccess, Msg: models.CodeSuccess.Message()}
		}
		defer func() {
			if err := releaseMergeLock(lockPath); err != nil {
				slog.Error("fileService.UploadFileChunk.ReleaseMergeLock", "upload_id", uploadId, "path", lockPath, "error", err)
			}
		}()
		slog.Info("fileService.UploadFileChunk.BeginMerge", "upload_id", uploadId)
		infoPath := filepath.Join(tmpPath, "info")
		file, err := os.ReadFile(infoPath)
		if err != nil {
			slog.Error("fileService.UploadFileChunk.ReadInfo", "upload_id", uploadId, "path", infoPath, "error", err)
			return uploadFailed()
		}
		var fi models.BeforeUploadFileRequest
		if err := json.Unmarshal(file, &fi); err != nil {
			slog.Error("fileService.UploadFileChunk.UnmarshalInfo", "upload_id", uploadId, "path", infoPath, "error", err)
			return uploadFailed()
		}
		objectID := xid.New().String()
		dstFile := filepath.Join(FILE_PATH, uid, objectID)
		if err := mergeAndVerify(uploadId, fi.FileName, dstFile, fi.FileHash); err != nil {
			slog.Error("fileService.UploadFileChunk.MergeAndVerify", "upload_id", uploadId, "file_name", fi.FileName, "path", dstFile, "expected_hash", fi.FileHash, "error", err)
			return uploadFailed()
		}

		fileInfo, err := os.Stat(dstFile)
		if err != nil {
			slog.Error("fileService.UploadFileChunk.StatMergedFile", "upload_id", uploadId, "path", dstFile, "error", err)
			return uploadFailed()
		}

		addFile := newFileRecord(fi, uid, fileInfo.Size())
		addFileContent := &repositories.FileContent{
			FileHash:    fi.FileHash,
			SizeBytes:   fileInfo.Size(),
			StorageType: "local",
			ObjectKey:   dstFile,
			MimeType:    addFile.MimeType,
		}
		if err := fs.fileRepo.SaveFile(ctx, addFile, addFileContent); err != nil {
			slog.Error("fileService.UploadFileChunk.SaveFile", "upload_id", uploadId, "file_name", fi.FileName, "object_key", dstFile, "hash", fi.FileHash, "error", err)
			return uploadFailed()
		}
		slog.Info("File uploaded and verified successfully", "upload_id", uploadId, "file_id", addFile.FID, "file_key", addFile.FileKey, "hash", fi.FileHash, "size_bytes", fileInfo.Size())
	}
	return models.CommonResult{Code: models.CodeSuccess, Msg: models.CodeSuccess.Message()}
}

// tryMergeLock atomically creates a lock file and reports whether this call acquired it.
func tryMergeLock(lockPath string) (bool, error) {
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("create merge lock %q: %w", lockPath, err)
	}
	if err := lockFile.Close(); err != nil {
		removeErr := os.Remove(lockPath)
		return false, fmt.Errorf("close merge lock %q: %w", lockPath, errors.Join(err, removeErr))
	}
	return true, nil
}

// releaseMergeLock removes a lock file acquired by tryMergeLock.
func releaseMergeLock(lockPath string) error {
	if err := os.Remove(lockPath); err != nil {
		return fmt.Errorf("remove merge lock %q: %w", lockPath, err)
	}
	return nil
}

// checkNeedMergeAndVerify reports whether every expected chunk index is marked done.
func checkNeedMergeAndVerify(tmpPath string) (bool, error) {
	infoPath := filepath.Join(tmpPath, "info")
	file, err := os.ReadFile(infoPath)
	if err != nil {
		return false, fmt.Errorf("read upload info %q: %w", infoPath, err)
	}
	var fi models.BeforeUploadFileRequest
	if err := json.Unmarshal(file, &fi); err != nil {
		return false, fmt.Errorf("unmarshal upload info %q: %w", infoPath, err)
	}
	if fi.ChunkCount <= 0 {
		return false, errors.New("upload info chunk count must be positive")
	}

	countPath := filepath.Join(tmpPath, "parts")
	parts, err := os.ReadFile(countPath)
	if err != nil {
		return false, fmt.Errorf("read completed parts %q: %w", countPath, err)
	}
	completed := make(map[int]struct{}, fi.ChunkCount)
	for _, line := range strings.Split(strings.TrimSpace(string(parts)), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != "done" {
			return false, fmt.Errorf("invalid completed part record %q", line)
		}
		index, err := strconv.Atoi(fields[0])
		if err != nil {
			return false, fmt.Errorf("parse completed part index %q: %w", fields[0], err)
		}
		if index < 0 || index >= fi.ChunkCount {
			return false, fmt.Errorf("completed part index %d out of range", index)
		}
		completed[index] = struct{}{}
	}
	if len(completed) == fi.ChunkCount {
		return true, nil
	}
	return false, nil
}

// recordChunkDone appends a completion record after a chunk has been written successfully.
func recordChunkDone(countPath string, chunkIndex int) error {
	if chunkIndex < 0 {
		return errors.New("chunk index must not be negative")
	}
	parts, err := os.OpenFile(countPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open completed parts file: %w", err)
	}
	_, writeErr := parts.WriteString(strconv.Itoa(chunkIndex) + " done\n")
	closeErr := parts.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("write completed part record: %w", errors.Join(writeErr, closeErr))
	}
	return nil
}

// mergeAndVerify checks the uploaded temporary file hash and copies verified data to its destination.
func mergeAndVerify(uploadId string, fileName string, to string, fileHash string) error {
	srcPath := getTmpFileDst(uploadId, fileName)
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open uploaded file: %w", err)
	}
	defer src.Close()

	hash := sha512.New()
	if _, err := io.Copy(hash, src); err != nil {
		return fmt.Errorf("hash uploaded file: %w", err)
	}
	hashSum := hash.Sum(nil)
	if fileHash != fmt.Sprintf("%x", hashSum) {
		return fmt.Errorf("mergeAndVerify checksum mismatch: expected %s, got %x", fileHash, hashSum)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind uploaded file: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("create verified destination file: %w", err)
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		removeErr := os.Remove(to)
		return fmt.Errorf("copy verified file: %w", errors.Join(copyErr, closeErr, removeErr))
	}
	return nil
}

// newFileRecord 按上传信息构建逻辑文件记录，秒传和真实上传共用。
func newFileRecord(req models.BeforeUploadFileRequest, ownerID string, sizeBytes int64) *repositories.GoPanFile {
	fileExt := strings.TrimPrefix(filepath.Ext(req.FileName), ".")
	var ext *string
	if fileExt != "" {
		ext = &fileExt
	}
	contentType := mime.TypeByExtension(filepath.Ext(req.FileName))
	var mimeType *string
	if contentType != "" {
		mimeType = &contentType
	}
	var parentID *string
	if strings.TrimSpace(req.FolderId) != "" {
		parentID = &req.FolderId
	}
	return &repositories.GoPanFile{
		OwnerID:   ownerID,
		FileType:  repositories.FileTypeFile,
		Name:      req.FileName,
		Ext:       ext,
		MimeType:  mimeType,
		SizeBytes: sizeBytes,
		ParentID:  parentID,
	}
}

// createUploadSession 创建临时上传目录与信息文件，并按文件大小预分配临时文件。
func createUploadSession(req models.BeforeUploadFileRequest) (string, error) {
	req.FileName = filepath.Base(req.FileName)
	uploadId := xid.New().String()
	tmpPath := filepath.Join(TMP_PATH, uploadId)
	if err := os.MkdirAll(tmpPath, 0755); err != nil {
		return "", fmt.Errorf("BeforeUploadFile create directory: %w", err)
	}
	jsonData, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("BeforeUploadFile marshal request: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmpPath, "info"), jsonData, 0644); err != nil {
		return "", fmt.Errorf("BeforeUploadFile create info file: %w", err)
	}
	f, err := os.OpenFile(getTmpFileDst(uploadId, req.FileName), os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return "", fmt.Errorf("BeforeUploadFile create temp file: %w", err)
	}
	defer f.Close()
	if err := f.Truncate(req.FileSize); err != nil {
		return "", fmt.Errorf("BeforeUploadFile truncate temp file: %w", err)
	}
	return uploadId, nil
}

// BeforeUploadFile 预上传检查：内容表已有相同哈希时直接插入逻辑文件记录并让 ref_count 加 1，
// 返回 CodeFileAlreadyUploaded 告知前端无需再调用分片上传接口；未命中时创建临时上传会话。
func (fs *fileService) BeforeUploadFile(ctx context.Context, uid string, req models.BeforeUploadFileRequest) models.CommonResult {
	req.FileName = filepath.Base(req.FileName)
	if strings.TrimSpace(uid) == "" ||
		strings.TrimSpace(req.FileName) == "" ||
		req.FileName == "." ||
		req.FileName == ".." ||
		strings.TrimSpace(req.FileHash) == "" ||
		req.FileSize < 0 {
		return models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		}
	}

	content, err := fs.fileRepo.GetContentByHash(ctx, req.FileHash)
	if err != nil {
		slog.Error("fileService.BeforeUploadFile.GetContentByHash", "hash", req.FileHash, "error", err)
		return models.CommonResult{
			Code: models.CodeServerError,
			Msg:  models.CodeServerError.Message(),
		}
	}
	if content != nil {
		addFile := newFileRecord(req, uid, content.SizeBytes)
		if err := fs.fileRepo.SaveFileWithExistingContent(ctx, addFile, content.ID); err != nil {
			slog.Error("fileService.BeforeUploadFile.SaveFileWithExistingContent", "hash", req.FileHash, "content_id", content.ID, "error", err)
			return models.CommonResult{
				Code: models.CodeServerError,
				Msg:  models.CodeServerError.Message(),
			}
		}
		slog.Info("fileService.BeforeUploadFile.Deduplicated", "hash", req.FileHash, "file_key", addFile.FileKey, "owner_id", uid)
		return models.CommonResult{
			Code: models.CodeFileAlreadyUploaded,
			Msg:  models.CodeFileAlreadyUploaded.Message(),
			Data: models.BeforeUploadResult{FileKey: addFile.FileKey},
		}
	}

	if req.ChunkCount <= 0 || req.ChunkSize <= 0 {
		return models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		}
	}
	uploadId, err := createUploadSession(req)
	if err != nil {
		slog.Error("fileService.BeforeUploadFile.CreateUploadSession", "file_name", req.FileName, "error", err)
		return models.CommonResult{
			Code: models.CodeServerError,
			Msg:  models.CodeServerError.Message(),
		}
	}
	return models.CommonResult{
		Code: models.CodeSuccess,
		Msg:  models.CodeSuccess.Message(),
		Data: models.BeforeUploadResult{UploadID: uploadId},
	}
}
func getTmpFileDst(uploadId, fileName string) string {
	tmpPath := filepath.Join(TMP_PATH, uploadId)
	dstFile := filepath.Join(tmpPath, fileName+".tmp")
	return dstFile
}
func (fs *fileService) DownLoadMyFile(ctx context.Context, ownerID, fid string) models.CommonResult {

	myFile, err := fs.fileRepo.GetMyFileById(ctx, ownerID, fid)
	if err != nil || myFile == nil {
		slog.Error("fileService DownLoadMyFile", "error", err, "ownerID=", ownerID, " fid=", fid)
		return models.CommonResult{
			Code: models.CodeFileDownloadFail,
		}
	}
	return models.CommonResult{
		Code: models.CodeSuccess,
		Data: models.FileInfo{
			FileName: myFile.Name,
			FilePath: myFile.FileContent.ObjectKey,
		},
	}
}
