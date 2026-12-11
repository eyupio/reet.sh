package gaffer

import "time"

// ControllerQuiet is how long an outcome's controller may stay silent before
// the person is told it has gone quiet.
const ControllerQuiet = 30 * time.Minute
