package workerrpc

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

const MaxReferenceImages = 2
const MaxReferenceBytes = 320 << 10
const MaxReferenceRequestBytes = 2 << 20

type ReferenceImage struct {
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}

func (r ReferenceImage) Extension() string {
	switch r.MediaType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	}
	return ""
}

func (r ReferenceImage) Valid() bool {
	if len(r.Data) == 0 || len(r.Data) > MaxReferenceBytes || r.Extension() == "" {
		return false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(r.Data))
	if err != nil || (format == "png") != (r.MediaType == "image/png") ||
		config.Width <= 0 || config.Height <= 0 || config.Width > 2048 || config.Height > 2048 {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(r.Data))
	return err == nil
}
