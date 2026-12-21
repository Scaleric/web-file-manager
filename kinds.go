package main

import (
	"path"
	"strings"
)

type fileKind string

const (
	kindDir     fileKind = "dir"
	kindImage   fileKind = "image"
	kindVideo   fileKind = "video"
	kindAudio   fileKind = "audio"
	kindPDF     fileKind = "pdf"
	kindText    fileKind = "text"
	kindArchive fileKind = "archive"
	kindOther   fileKind = "other"
)

var extKind = map[string]fileKind{
	// image
	".jpg": kindImage, ".jpeg": kindImage, ".png": kindImage, ".gif": kindImage,
	".webp": kindImage, ".svg": kindImage, ".bmp": kindImage, ".ico": kindImage,
	".avif": kindImage, ".tif": kindImage, ".tiff": kindImage,
	// video (browser playability depends on codec, e.g. mkv/avi often won't)
	".mp4": kindVideo, ".webm": kindVideo, ".mov": kindVideo, ".m4v": kindVideo,
	".mkv": kindVideo, ".avi": kindVideo, ".ogv": kindVideo,
	// audio
	".mp3": kindAudio, ".wav": kindAudio, ".ogg": kindAudio, ".oga": kindAudio,
	".flac": kindAudio, ".m4a": kindAudio, ".aac": kindAudio, ".opus": kindAudio,
	".pdf": kindPDF,
	// archive
	".zip": kindArchive, ".tar": kindArchive, ".tgz": kindArchive,
	".gz": kindArchive, ".bz2": kindArchive, ".tbz2": kindArchive,
	".xz": kindArchive, ".7z": kindArchive, ".rar": kindArchive, ".zst": kindArchive,
	// text / code / config
	".txt": kindText, ".md": kindText, ".markdown": kindText, ".log": kindText,
	".json": kindText, ".jsonc": kindText, ".yaml": kindText, ".yml": kindText,
	".toml": kindText, ".ini": kindText, ".conf": kindText, ".cfg": kindText,
	".env": kindText, ".sh": kindText, ".bash": kindText, ".zsh": kindText,
	".py": kindText, ".js": kindText, ".mjs": kindText, ".ts": kindText,
	".tsx": kindText, ".jsx": kindText, ".css": kindText, ".html": kindText,
	".htm": kindText, ".xml": kindText, ".csv": kindText, ".tsv": kindText,
	".go": kindText, ".rs": kindText, ".c": kindText, ".h": kindText,
	".cpp": kindText, ".hpp": kindText, ".java": kindText, ".php": kindText,
	".rb": kindText, ".sql": kindText, ".dockerfile": kindText,
	".gitignore": kindText, ".properties": kindText, ".service": kindText,
	".vue": kindText, ".svelte": kindText, ".lua": kindText, ".pl": kindText,
}

var textBaseNames = map[string]bool{
	"dockerfile": true, "makefile": true, "readme": true, "license": true,
	".gitignore": true, ".env": true, ".dockerignore": true,
}

func kindOf(name string, isDir bool) fileKind {
	if isDir {
		return kindDir
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tar.bz2") ||
		strings.HasSuffix(lower, ".tar.xz") {
		return kindArchive
	}
	if k, ok := extKind[path.Ext(lower)]; ok {
		return k
	}
	if textBaseNames[lower] {
		return kindText
	}
	return kindOther
}

// Explicit MIME types for preview streaming. Serving the right type (plus
// Range support from http.ServeContent) is what makes in-browser video and
// audio seeking work.
var mimeByExt = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm",
	".mov": "video/quicktime", ".mkv": "video/x-matroska",
	".avi": "video/x-msvideo", ".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".oga": "audio/ogg", ".flac": "audio/flac", ".m4a": "audio/mp4",
	".aac": "audio/aac", ".opus": "audio/opus",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
	".bmp": "image/bmp", ".ico": "image/x-icon", ".avif": "image/avif",
	".tif": "image/tiff", ".tiff": "image/tiff",
	".pdf": "application/pdf",
	".txt": "text/plain; charset=utf-8", ".md": "text/plain; charset=utf-8",
	".log": "text/plain; charset=utf-8",
}

func mimeOf(name string) string {
	if m, ok := mimeByExt[strings.ToLower(path.Ext(name))]; ok {
		return m
	}
	return "application/octet-stream"
}

// Extensions whose contents are already compressed; zip-download stores
// them instead of wasting CPU re-deflating video.
var storedExts = map[string]bool{
	".mp4": true, ".mkv": true, ".webm": true, ".mov": true, ".avi": true,
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	".mp3": true, ".flac": true, ".ogg": true, ".zip": true, ".gz": true,
	".bz2": true, ".xz": true, ".7z": true, ".rar": true, ".pdf": true,
}
