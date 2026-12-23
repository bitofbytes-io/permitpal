package repository

import "errors"

var ErrNotFound = errors.New("not found")
var ErrHoursChanged = errors.New("recorded hours changed")
