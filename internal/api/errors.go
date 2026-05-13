package api

import "errors"

// ErrUnsupportedMedia is returned by DecodeJSON when the request body
// is not advertised as application/json. Handlers convert it to a 415.
var ErrUnsupportedMedia = errors.New("api: unsupported media type")
