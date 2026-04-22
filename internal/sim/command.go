package sim

type Command interface {
	ID() string
	Kind() string
}

type Goto struct {
	CommandID string
	Lat       float64
	Lon       float64
	Alt       float64
	Speed     *float64
}

func (c Goto) ID() string   { return c.CommandID }
func (c Goto) Kind() string { return "goto" }

type Waypoint struct {
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Alt   float64  `json:"alt"`
	Speed *float64 `json:"speed,omitempty"`
}

type Trajectory struct {
	CommandID string
	Waypoints []Waypoint
	Loop      int
}

func (c Trajectory) ID() string   { return c.CommandID }
func (c Trajectory) Kind() string { return "trajectory" }

type Stop struct{ CommandID string }

func (c Stop) ID() string   { return c.CommandID }
func (c Stop) Kind() string { return "stop" }

type Hold struct{ CommandID string }

func (c Hold) ID() string   { return c.CommandID }
func (c Hold) Kind() string { return "hold" }
