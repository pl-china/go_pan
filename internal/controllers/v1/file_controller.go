package v1

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"go_pan/internal/models"
	"go_pan/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

const (
	MAX_UPLOAD_SIZE      = 10 << 20
	TMP_FILE_PATH_PREFIX = "/go-pan/tmp/"
	FILE_PATH_PREFIX     = "/go-pan/file"
	defaultFileListPage  = 1
	defaultFileListLimit = 50
)

type fileController struct {
	fileService services.FileService
	userService services.UserService
}

func NewFileController(file services.FileService, userService services.UserService) *fileController {
	return &fileController{fileService: file, userService: userService}
}
func (f *fileController) BeforeUploadFile(ctx *gin.Context) {
	var req models.BeforeUploadFileRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusOK, models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message()})
		return
	}
	ctx.JSON(http.StatusOK, f.fileService.BeforeUploadFile(ctx, ctx.GetString("uid"), req))
}
func (f *fileController) UploadFile(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, MAX_UPLOAD_SIZE)
	reader, err := ctx.Request.MultipartReader()
	if err != nil {
		ctx.JSON(http.StatusOK, models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message()})
		return
	}
	uid := ctx.GetString("uid")
	result := f.fileService.UploadFileChunk(ctx.Request.Context(), reader, uid)

	ctx.JSON(http.StatusOK, result)

}

func (f *fileController) GetMyFiles(ctx *gin.Context) {
	uid := ctx.GetString("uid")
	pageNumber := defaultFileListPage
	if rawPage, exists := ctx.GetQuery("page"); exists {
		parsedPage, err := strconv.Atoi(rawPage)
		if err != nil {
			ctx.JSON(http.StatusOK, models.CommonResult{
				Code: models.CodeInvalidParams,
				Msg:  models.CodeInvalidParams.Message(),
			})
			return
		}
		pageNumber = parsedPage
	}

	limit := defaultFileListLimit
	if rawLimit, exists := ctx.GetQuery("limit"); exists {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil {
			ctx.JSON(http.StatusOK, models.CommonResult{
				Code: models.CodeInvalidParams,
				Msg:  models.CodeInvalidParams.Message(),
			})
			return
		}
		limit = parsedLimit
	}

	result := f.fileService.GetMyFiles(
		ctx.Request.Context(),
		uid,
		ctx.Query("parent_id"),
		pageNumber,
		limit,
	)
	ctx.JSON(http.StatusOK, result)
}

func (fc *fileController) DownLoadMyFile(ctx *gin.Context) {
	fileId := strings.TrimSpace(ctx.Param("fid"))
	uid := ctx.GetString("uid")
	result := fc.fileService.DownLoadMyFile(ctx, uid, fileId)
	if result.Code != models.CodeSuccess {
		ctx.AbortWithStatusJSON(http.StatusNotFound, result)
		return
	}

	fileInfo, ok := result.Data.(models.FileInfo)
	if !ok || fileInfo.FileName == "" || fileInfo.FilePath == "" {
		err := errors.New("download result data has an invalid type or missing fields")
		slog.Error("fileController.DownLoadMyFile", "uid", uid, "fid", fileId, "error", err)
		ctx.AbortWithStatusJSON(http.StatusNotFound, models.CommonResult{
			Code: models.CodeFileDownloadFail,
			Msg:  models.CodeFileDownloadFail.Message(),
		})
		return
	}

	extension := filepath.Ext(fileInfo.FileName)
	validExtension := len(extension) > 1
	for i := 1; validExtension && i < len(extension); i++ {
		char := extension[i]
		validExtension = char >= 'a' && char <= 'z' ||
			char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9'
	}
	if !validExtension {
		extension = ""
	}
	fallbackFileName := xid.New().String() + extension

	ctx.Header("Content-Disposition",
		`attachment; filename="`+fallbackFileName+`"; filename*=UTF-8''`+url.PathEscape(fileInfo.FileName))
	ctx.Header("Content-Type", "application/octet-stream")
	ctx.Header("Access-Control-Expose-Headers", "Content-Disposition")

	ctx.File(fileInfo.FilePath)
}
