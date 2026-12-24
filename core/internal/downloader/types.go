package downloader

import "time"

type MojangManifest struct {
	Latest struct {
		Release string `json:"release"`
	} `json:"latest"`
	Versions []MojangVersion `json:"versions"`
}

type MojangVersion struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Type string `json:"type"`
}

type PaperProject struct {
	Versions map[string][]string `json:"versions"`
}

type FlaggedGameVersion struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

type MojangVersionDetails struct {
	Downloads struct {
		Server struct {
			URL  string `json:"url"`
			SHA1 string `json:"sha1"`
		} `json:"server"`
		Client struct {
			URL  string `json:"url"`
			SHA1 string `json:"sha1"`
		} `json:"client"`
	} `json:"downloads"`
	AssetIndex struct {
		URL string `json:"url"`
	} `json:"assetIndex"`
	JavaVersion struct {
		MajorVersion int `json:"majorVersion"`
	} `json:"javaVersion"`
}

type PaperBuild struct {
	ID        int                      `json:"id"`
	Channel   string                   `json:"channel"`
	Downloads map[string]PaperDownload `json:"downloads"`
}

type PaperDownload struct {
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Checksums map[string]string `json:"checksums"`
}

type FabricLoader struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

type FabricInstaller struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
	Url     string `json:"url"`
}

type QuiltLoader struct {
	Version string `json:"version"`
}

type QuiltLoaderForMC struct {
	Loader QuiltLoader `json:"loader"`
}

type QuiltInstaller struct {
	Version string `json:"version"`
	URL     string `json:"url"`
}

type ArclightListing struct {
	Files []ArclightEntry `json:"files"`
}

type ArclightEntry struct {
	Name         string    `json:"name"`
	LastModified time.Time `json:"last-modified"`
	Permlink     string    `json:"permlink"`
}

type ForgePromotions struct {
	Homepage string            `json:"homepage"`
	Promos   map[string]string `json:"promos"`
}

type NeoForgeMavenMetadata struct {
	Versioning struct {
		Versions struct {
			Version []string `xml:"version"`
		} `xml:"versions"`
	} `xml:"versioning"`
}
