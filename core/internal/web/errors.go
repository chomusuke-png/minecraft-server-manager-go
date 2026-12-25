package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/cloudflare"
	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/playitapi"
	"minecraft-manager/internal/schedule"
	"minecraft-manager/internal/supervisor"
	"minecraft-manager/internal/world"
)

const (
	codeAuthRequired           = "auth.required"
	codeInvalidCredentials     = "auth.invalid_credentials"
	codeTooManyAttempts        = "auth.too_many_attempts"
	codeSetupDone              = "auth.setup_done"
	codeSetupTokenInvalid      = "auth.setup_token_invalid"
	codePasswordWeak           = "auth.password_weak"
	codeUsernameInvalid        = "auth.username_invalid"
	codeBadRequest             = "request.invalid"
	codeForbiddenOrigin        = "request.origin"
	codeInstanceBusy           = "instance.busy"
	codeConfirmMismatch        = "instance.confirm_mismatch"
	codeJobNotFound            = "job.not_found"
	codeEULARequired           = "eula.must_accept"
	codeInternal               = "internal.error"
	codeForbidden              = "auth.forbidden"
	codePropertyNeedsConsole   = "properties.needs_console"
	codePasswordChangeRequired = "auth.password_change_required"
	codePasswordLong           = "auth.password_long"
	codePasswordSame           = "auth.password_same"
	codeCurrentPasswordWrong   = "auth.current_password_wrong"
	codeUserExists             = "user.exists"
	codeUserNotFound           = "user.not_found"
	codeLastAdmin              = "user.last_admin"
	codeOwnPassword            = "user.own_password"
	codeRoleNotFound           = "role.not_found"
	codeRoleExists             = "role.exists"
	codeRoleNameInvalid        = "role.name_invalid"
	codePermissionInvalid      = "role.permission_invalid"
	codeUploadTooLarge         = "file.upload_too_large"
	codeNoCrashLog             = "crash.no_log"
	codeIconInvalid            = "icon.invalid"
	codeAddonBulkFailed        = "addon.bulk_failed"
	codeTaskNotFound           = "task.not_found"
	codeSessionNotFound        = "session.not_found"
	codeSecondStepRequired     = "auth.code_required"
	codeSecondStepInvalid      = "auth.code_invalid"
	codeTwoFactorOn            = "two_factor.on"
	codeTwoFactorOff           = "two_factor.off"
	codeTwoFactorNotStarted    = "two_factor.not_started"
	codeOwnTwoFactor           = "user.own_two_factor"
	codeWorldStopFirst         = "world.stop_first"
	codeRulesNoAnswer          = "rules.no_answer"
	codeRulesInvalid           = "rules.invalid"
	codeRulesNotApplied        = "rules.not_applied"
	codeUpdateRunning          = "update.running"
	codeUpdateUnavailable      = "update.unavailable"
	codeUpdateFailed           = "update.failed"
	codeUpdateBusy             = "update.busy"
)

var webCodes = []string{
	codeAuthRequired, codeInvalidCredentials, codeTooManyAttempts, codeSetupDone,
	codeSetupTokenInvalid, codePasswordWeak, codeUsernameInvalid, codeBadRequest,
	codeForbiddenOrigin, codeInstanceBusy, codeConfirmMismatch, codeJobNotFound,
	codeEULARequired, codeInternal,
	codeForbidden, codePropertyNeedsConsole, codePasswordChangeRequired, codePasswordLong, codePasswordSame, codeCurrentPasswordWrong,
	codeUserExists, codeUserNotFound, codeLastAdmin, codeOwnPassword, codeRoleNotFound, codeRoleExists,
	codeRoleNameInvalid, codePermissionInvalid, codeUploadTooLarge, codeNoCrashLog, codeIconInvalid,
	files.CodeNotFound, files.CodePathInvalid, files.CodeNotText, files.CodeTooLarge, files.CodeExists,
	files.CodeChanged, files.CodeProtected, files.CodeFailed,
	codeAddonBulkFailed, codePluginsUnsupported, codePluginSearchFailed, codePluginNoVersion, codePluginInstalled, codePluginExternal, codePluginNeeds, codePluginNotAPlugin, codePluginDependency, codePluginInstallFailed,
	codePluginStopFirst, codePluginOldVersion,
	codeBackupNotReady, codeBackupSaveTimeout, codeBackupServerChanged, codeBackupNoServer, codeBackupNoteInvalid, codeBackupTool, codeBackupPluginChanged, codeBackupPathInvalid, codeBackupBeforeInstall,
	backup.CodeFailed, backup.CodeNotFound, backup.CodeFolderMissing, backup.CodePluginsUnavailable, backup.CodeRestoreFailed, backup.CodeIncomplete, backup.CodeDamaged, codeBackupSkipped,
	world.CodeNotFound, world.CodeExists, world.CodeNameInvalid, world.CodeNotZip, world.CodeNoWorld, world.CodeBedrock, world.CodeNoSpace, world.CodeFailed, codeWorldStopFirst,
	codeRulesNoAnswer, codeRulesInvalid, codeRulesNotApplied,
	codeSessionNotFound, codeSecondStepRequired, codeSecondStepInvalid, codeTwoFactorOn, codeTwoFactorOff, codeTwoFactorNotStarted, codeOwnTwoFactor,
	codeTaskNotFound, schedule.CodeInvalid, codeAppearanceInvalid,
	codeUpdateRunning, codeUpdateUnavailable, codeUpdateFailed, codeUpdateBusy,
	codeDomainFailed, codeDomainConflict, codeDomainNotReady, codeDomainUpdated, codeDomainUpdateFailed, codeCloudflareMissing,
	playitapi.CodeFailed, playitapi.CodeUnlinked, playitapi.CodeWebOnly, playitapi.CodeLimit, playitapi.CodePremium, playitapi.CodeUnverified, playitapi.CodeAgentTooOld,
	codePlayitNotUsed, codePlayitPending, codePlayitNothing, codePlayitNotFound,
	cloudflare.CodeFailed, cloudflare.CodeBadToken, cloudflare.CodeNoZones, cloudflare.CodeZoneMissing,
	codeIntegrationNotFound, codeIntegrationMissing, codeIntegrationOff, codeIntegrationNoPage, codePlayerNoHead, codePlayerNoStats, codePlayerInvalid, codePlayerActionInvalid, codePlayerReasonInvalid,
	codeModsUnsupported, codeModSearchFailed, codeModNoVersion, codeModInstalled, codeModExternal, codeModDependency,
	codeModInstallFailed, codeModStopFirst, codeModClientOnly, codeModTooMany,
}

type apiError struct {
	Code    string      `json:"code"`
	Params  i18n.Params `json:"params,omitempty"`
	Message string      `json:"message"`
}

var statusFor = map[string]int{
	codeAuthRequired:                 http.StatusUnauthorized,
	codeInvalidCredentials:           http.StatusUnauthorized,
	codeTooManyAttempts:              http.StatusTooManyRequests,
	codeSetupDone:                    http.StatusConflict,
	codeSetupTokenInvalid:            http.StatusForbidden,
	codeForbiddenOrigin:              http.StatusForbidden,
	codeInstanceBusy:                 http.StatusConflict,
	codeJobNotFound:                  http.StatusNotFound,
	codeTaskNotFound:                 http.StatusNotFound,
	codeSessionNotFound:              http.StatusNotFound,
	codeSecondStepRequired:           http.StatusUnauthorized,
	codeSecondStepInvalid:            http.StatusUnauthorized,
	codeTwoFactorOn:                  http.StatusConflict,
	codeTwoFactorOff:                 http.StatusConflict,
	codeTwoFactorNotStarted:          http.StatusConflict,
	codeUpdateRunning:                http.StatusConflict,
	codeUpdateUnavailable:            http.StatusConflict,
	codeForbidden:                    http.StatusForbidden,
	codePropertyNeedsConsole:         http.StatusForbidden,
	codePasswordChangeRequired:       http.StatusForbidden,
	codeUserExists:                   http.StatusConflict,
	codeUserNotFound:                 http.StatusNotFound,
	codeLastAdmin:                    http.StatusConflict,
	codeRoleExists:                   http.StatusConflict,
	codeRoleNotFound:                 http.StatusNotFound,
	codeInternal:                     http.StatusInternalServerError,
	"instance.not_found":             http.StatusNotFound,
	"instance.locked_cli":            http.StatusConflict,
	"instance.locked_panel":          http.StatusConflict,
	files.CodeNotFound:               http.StatusNotFound,
	files.CodeExists:                 http.StatusConflict,
	files.CodeChanged:                http.StatusConflict,
	files.CodeProtected:              http.StatusForbidden,
	files.CodeTooLarge:               http.StatusRequestEntityTooLarge,
	files.CodeFailed:                 http.StatusInternalServerError,
	codeUploadTooLarge:               http.StatusRequestEntityTooLarge,
	codeBackupNotReady:               http.StatusConflict,
	codeBackupTool:                   http.StatusBadGateway,
	backup.CodeNotFound:              http.StatusNotFound,
	backup.CodeFolderMissing:         http.StatusConflict,
	backup.CodeFailed:                http.StatusInternalServerError,
	world.CodeNotFound:               http.StatusNotFound,
	world.CodeExists:                 http.StatusConflict,
	world.CodeFailed:                 http.StatusInternalServerError,
	world.CodeNoSpace:                http.StatusInsufficientStorage,
	codeWorldStopFirst:               http.StatusConflict,
	codeRulesNoAnswer:                http.StatusBadGateway,
	codeRulesNotApplied:              http.StatusConflict,
	codeNoCrashLog:                   http.StatusNotFound,
	codePluginSearchFailed:           http.StatusBadGateway,
	codePlayerNoHead:                 http.StatusNotFound,
	codePlayerNoStats:                http.StatusNotFound,
	codeIntegrationNotFound:          http.StatusNotFound,
	codeIntegrationMissing:           http.StatusConflict,
	codeIntegrationOff:               http.StatusConflict,
	codeIntegrationNoPage:            http.StatusConflict,
	codeDomainFailed:                 http.StatusBadGateway,
	codeDomainConflict:               http.StatusConflict,
	codeDomainNotReady:               http.StatusConflict,
	codeCloudflareMissing:            http.StatusConflict,
	cloudflare.CodeFailed:            http.StatusBadGateway,
	codeModSearchFailed:              http.StatusBadGateway,
	playitapi.CodeFailed:             http.StatusBadGateway,
	playitapi.CodeUnlinked:           http.StatusConflict,
	playitapi.CodeWebOnly:            http.StatusConflict,
	playitapi.CodeLimit:              http.StatusConflict,
	playitapi.CodePremium:            http.StatusConflict,
	playitapi.CodeUnverified:         http.StatusConflict,
	playitapi.CodeAgentTooOld:        http.StatusConflict,
	codePlayitNotUsed:                http.StatusConflict,
	codePlayitPending:                http.StatusConflict,
	codePlayitNotFound:               http.StatusConflict,
	codePlayitNothing:                http.StatusConflict,
	"addon.not_found":                http.StatusNotFound,
	"addon.too_large":                http.StatusRequestEntityTooLarge,
	"properties.missing":             http.StatusConflict,
	"addon.upload_failed":            http.StatusInternalServerError,
	"instance.exists":                http.StatusConflict,
	"server.already_running":         http.StatusConflict,
	"server.not_running":             http.StatusConflict,
	"server.port_in_use":             http.StatusConflict,
	"properties.already_configured":  http.StatusConflict,
	"install.failed":                 http.StatusBadGateway,
	"mc_version.unavailable":         http.StatusBadGateway,
	"instance.create_failed":         http.StatusInternalServerError,
	"instance.meta_save_failed":      http.StatusInternalServerError,
	"instance.remove_failed":         http.StatusInternalServerError,
	"properties.write_failed":        http.StatusInternalServerError,
	"install.meta_not_saved":         http.StatusInternalServerError,
	supervisor.CodeNotInstalled:      http.StatusConflict,
	supervisor.CodeEULANotAccepted:   http.StatusConflict,
	supervisor.CodePropertiesMissing: http.StatusConflict,
	supervisor.CodeJavaMissing:       http.StatusConflict,
	supervisor.CodeJavaIncompatible:  http.StatusConflict,
}

// uno que no sea traducible se muestra como error interno con su texto, para no
// esconderle nada al administrador
func toAPIError(err error, language string) (int, apiError) {
	var translatable *i18n.Error
	if !errors.As(err, &translatable) {
		translatable = i18n.NewError(codeInternal, i18n.Params{"error": err.Error()})
	}

	status, ok := statusFor[translatable.Code]
	if !ok {
		status, ok = integrationErrors[translatable.Code]
	}
	if !ok {
		status = http.StatusBadRequest
	}
	return status, apiError{
		Code:    translatable.Code,
		Params:  translatable.Params,
		Message: translatable.In(language),
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := toAPIError(err, languageOf(r))
	writeJSON(w, status, map[string]apiError{"error": body})
}

func languageOf(r *http.Request) string {
	if language := r.URL.Query().Get("lang"); language != "" {
		return i18n.Normalize(language)
	}
	header := r.Header.Get("Accept-Language")
	first, _, _ := strings.Cut(header, ",")
	first, _, _ = strings.Cut(first, ";")
	return i18n.Normalize(first)
}

const maxBodyBytes = 1 << 20

// readJSON lee el cuerpo en target y rechaza campos desconocidos, para que un
// error de tipeo en el panel no pase en silencio
func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()})
	}
	return nil
}
