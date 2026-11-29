// Package purchase は、購入 (POST /v1/purchases) を持つ
//   - DB も外部のサービスも使わず、決まった時間だけ待ってから、購入の ID と版を返す
//   - 処理中のリクエストがあるうちに古いタスクが止められたとき、そのリクエストがどうなるかを確かめるために使う
package purchase
