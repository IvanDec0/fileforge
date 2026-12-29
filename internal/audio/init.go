package audio

import "fileforge-desktop/internal/registry"

func init() {
	registry.GetGlobalRegistry().SafeRegisterTool(NewExtractTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewConvertTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewNormalizeTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewChaptersTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewTagsTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewCleanupTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewTrimSilenceTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewMergeTool())
}
