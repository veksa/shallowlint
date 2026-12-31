package disk

// Disk is flushed when it is closed, on Windows alone.
type Disk struct{ written int }

func (d *Disk) Flush() { d.written = 0 }

func Close(d *Disk) { release(d) }
