package main

// mtDecoder turns a stream of evdev events into single-finger pen events.
// It implements the Linux MT-B (slot) protocol: contacts are addressed by
// ABS_MT_SLOT, a contact starts when ABS_MT_TRACKING_ID becomes >= 0 and ends
// when it becomes -1, and positions are only committed on SYN_REPORT.
//
// Only one contact is followed -- the first one that goes down while no stroke
// is active -- which is what a finger-drawn stroke needs. It is kept free of
// build tags so the protocol handling can be unit tested on any machine.
type mtSlot struct {
	id    int32
	x, y  int32
	hasID bool
	hasXY bool
}

type mtDecoder struct {
	slots []mtSlot
	cur   int

	penSlot int
	penDown bool
	// penByID records how the current stroke was started, so the matching lift
	// signal is used: ABS_MT_TRACKING_ID, or BTN_TOUCH on drivers without ids.
	penByID bool
	penX    int
	penY    int

	btnTouch    bool
	sawBtnTouch bool

	mapXY func(rx, ry int) (int, int)
	emit  func(kind, x, y int)
}

func newMTDecoder(slots int, mapXY func(int, int) (int, int), emit func(int, int, int)) *mtDecoder {
	return &mtDecoder{
		slots: make([]mtSlot, slots),
		// Slot 0 by default: the KPW3's cyttsp4_mt declares ABS_MT_SLOT support
		// but never emits a slot event, so every contact arrives addressed to
		// slot 0 implicitly. Waiting for an explicit slot would drop every
		// event and no stroke would ever start.
		cur:     0,
		penSlot: -1,
		mapXY:   mapXY,
		emit:    emit,
	}
}

const (
	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	absMTSlot       = 0x2f
	absMTPositionX  = 0x35
	absMTPositionY  = 0x36
	absMTTrackingID = 0x39

	btnTouch = 0x14a
)

func (d *mtDecoder) handle(typ, code uint16, val int32) {
	switch typ {
	case evAbs:
		switch code {
		case absMTSlot:
			if int(val) >= 0 && int(val) < len(d.slots) {
				d.cur = int(val)
			}
		case absMTTrackingID:
			if d.cur >= 0 {
				s := &d.slots[d.cur]
				s.id, s.hasID = val, true
			}
		case absMTPositionX:
			if d.cur >= 0 {
				s := &d.slots[d.cur]
				s.x, s.hasXY = val, true
			}
		case absMTPositionY:
			if d.cur >= 0 {
				s := &d.slots[d.cur]
				s.y, s.hasXY = val, true
			}
		}
	case evKey:
		if code == btnTouch {
			d.btnTouch = val != 0
			d.sawBtnTouch = true
		}
	case evSyn:
		if code == 0 {
			d.report()
		}
	}
}

func (d *mtDecoder) report() {
	if d.penDown {
		s := &d.slots[d.penSlot]
		var lift bool
		if d.penByID {
			lift = s.hasID && s.id < 0
		} else {
			lift = d.sawBtnTouch && !d.btnTouch
		}
		if lift {
			d.emit(TouchUp, d.penX, d.penY)
			d.penSlot, d.penDown, d.penByID = -1, false, false
			return
		}
		if s.hasXY {
			x, y := d.mapXY(int(s.x), int(s.y))
			if x != d.penX || y != d.penY {
				d.penX, d.penY = x, y
				d.emit(TouchMove, x, y)
			}
		}
		return
	}

	// Adopt the first contact that has both a tracking id and a position.
	for i := range d.slots {
		s := &d.slots[i]
		if s.hasID && s.id >= 0 && s.hasXY {
			d.adopt(i, true)
			return
		}
	}
	// Drivers that never send tracking ids: BTN_TOUCH plus a position is a contact.
	if d.sawBtnTouch && d.btnTouch {
		for i := range d.slots {
			s := &d.slots[i]
			if !s.hasID && s.hasXY {
				d.adopt(i, false)
				return
			}
		}
	}
}

func (d *mtDecoder) adopt(slot int, byID bool) {
	s := &d.slots[slot]
	d.penSlot, d.penDown, d.penByID = slot, true, byID
	d.penX, d.penY = d.mapXY(int(s.x), int(s.y))
	d.emit(TouchDown, d.penX, d.penY)
}
