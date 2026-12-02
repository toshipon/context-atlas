# Private Endpoint の設定手順

## 設定手順

1. network モジュールで、Private Endpoint 用のサブネットを作る。
2. key_vault に Private Endpoint を作り、プライベート DNS ゾーンに登録する。
3. postgresql に Private Endpoint を作る。
4. redis に Private Endpoint を作る。
5. 公開のアクセスを無効にする。
6. Container Apps から名前が引けることを確かめる。
