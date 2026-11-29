package purchase

// request は、購入の本文
//   - 中身は使わない。JSON のオブジェクトか (空の {} を含む) だけを確かめる。知らない項目は無視する
type request struct{}
