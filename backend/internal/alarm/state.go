package alarm

// State は、アラームの状態 (detail.state.value と detail.previousState.value)
//
// DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html
type State string

// アラームの状態
const (
	StateOK               State = "OK"
	StateAlarm            State = "ALARM"
	StateInsufficientData State = "INSUFFICIENT_DATA"
)
