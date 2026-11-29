// Package alarm は、CloudWatch のアラームの通知で扱う値 (届いたイベントと、親の投稿が表す状態) を持つ
//   - AWS の SDK と Slack には依存しない
//   - 通知するのは、ALARM になったこと (前の状態は問わない) と、ALARM から OK に戻ったことだけ
package alarm
