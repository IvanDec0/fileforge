package files

import "fileforge-desktop/internal/registry"

func init() {
	registry.GetGlobalRegistry().SafeRegisterTool(NewChecksumTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewRenameTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewArchiveTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewExtractTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewShredTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewEncryptTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewDecryptTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewSplitTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewJoinTool())
}
