package build

import (
	"path"
	"strings"
)

// Kinds, in the order used for colours and legends.
const (
	Textures = "Textures"
	Audio    = "Audio"
	Scenes   = "Scenes and models"
	Code     = "Code and binaries"
	Video    = "Video"
	Fonts    = "Fonts"
	Packs    = "Engine data files"
	Other    = "Other"
)

var kinds = map[string]string{}

func init() {
	for kind, exts := range map[string]string{
		Textures: "png jpg jpeg webp tga bmp dds ktx ktx2 astc exr hdr svg gif ico icns psd tif tiff " +
			"ctex stex ctexarray ctex3d image s3tc etc etc2 bptc lmbake ress",
		Audio: "wav ogg mp3 flac opus m4a aac mod xm it mid midi bank wem bnk fsb sf2 " +
			"sample oggvorbisstr oggstr mp3str resource",
		Scenes: "scn tscn res tres mesh glb gltf fbx obj dae blend anim occ material multimesh " +
			"shader gdshader gdshaderinc",
		Code: "exe dll so dylib a lib wasm js mjs gd gdc gde gdextension cs lua py pdb x86_64 x86 arm64 " +
			"dex jar class node pyc debug",
		Video: "ogv webm mp4 mov avi mkv bk2 bik usm wmv",
		Fonts: "ttf otf woff woff2 ttc fnt font fontdata",
		Packs: "pck pak ucas utoc assets bundle unity3d data unityweb assetbundle cache upk uasset uexp ubulk umap",
	} {
		for _, e := range strings.Fields(exts) {
			kinds[e] = kind
		}
	}
}

// KindOf sorts a file by its name alone.
func KindOf(p string) string {
	name := strings.ToLower(path.Base(p))
	for _, z := range []string{".br", ".gz", ".remap"} {
		name = strings.TrimSuffix(name, z)
	}
	if strings.HasSuffix(name, ".import") {
		return Other
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		if k, ok := kinds[name[i+1:]]; ok {
			return k
		}
		// Versioned libraries, such as libfoo.so.1
		if strings.Contains(name, ".so.") {
			return Code
		}
		return Other
	}
	if strings.HasPrefix(name, "level") || strings.HasPrefix(name, "globalgamemanagers") {
		return Packs // Unity scene and settings files have no extension
	}
	return Other
}

// leftover names the reason a file looks like it was not meant for players.
func leftover(p string) string {
	low := strings.ToLower(p)
	base := path.Base(low)
	for _, dir := range strings.Split(path.Dir(low), "/") {
		switch {
		case strings.HasSuffix(dir, "_donotship"), strings.Contains(dir, "dontshipitwithyourgame"):
			return "Unity marks this folder as not for shipping"
		case strings.HasSuffix(dir, ".dsym"):
			return "Debug symbols"
		case dir == ".git" || dir == ".svn":
			return "Version control data"
		}
	}
	switch base {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return "Created by the operating system"
	case "steam_appid.txt":
		return "Only needed while developing"
	}
	switch path.Ext(base) {
	case ".pdb":
		return "Debug symbols"
	case ".psd", ".blend", ".blend1", ".kra", ".xcf", ".aseprite", ".ase", ".spp", ".max", ".ma", ".mb":
		return "Source art"
	}
	return ""
}
