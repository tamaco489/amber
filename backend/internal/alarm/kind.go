package alarm

// Kind は、通知の種類
type Kind int

// 通知の種類
const (
	KindAlarm Kind = iota + 1 // ALARM になった
	KindOK                    // ALARM から OK に戻った
)

var kindNames = map[Kind]string{
	KindAlarm: "alarm",
	KindOK:    "ok",
}

func (k Kind) String() string {
	name, ok := kindNames[k]
	if !ok {
		return "unknown"
	}
	return name
}

// kindOf は、今と前の状態から、通知の種類を返す。通知しない変化 (データ不足との行き来など) は false を返す
func kindOf(state, previous State) (Kind, bool) {
	if state == StateAlarm {
		return KindAlarm, true
	}
	if state == StateOK && previous == StateAlarm {
		return KindOK, true
	}
	return 0, false
}
