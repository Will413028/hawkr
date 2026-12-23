import Foundation

struct MockProduct: Identifiable, Hashable {
  let id: Int
  let title: String
  let price: String
  var original: String?
  var rating: String?
  var reviews = 0
  let store: String
  let symbol: String
  let hue: Double
  var soldOut = false
}

struct MockBlock: Identifiable {
  let title: String
  let intro: String
  let products: [MockProduct]
  var id: String { title }
}

struct MockCategory: Identifiable, Hashable {
  let name: String
  let children: [String]
  var id: String { name }
}

enum MockData {
  static let products = [
    MockProduct(
      id: 1, title: "重磅純棉圓領短袖上衣", price: "NT$490", original: "NT$690", rating: "4.8",
      reviews: 126, store: "日常織物", symbol: "tshirt", hue: 0.09),
    MockProduct(
      id: 2, title: "主動降噪藍牙耳機 40 小時續航", price: "NT$2,480", rating: "4.6", reviews: 58,
      store: "聲音實驗室", symbol: "headphones", hue: 0.6),
    MockProduct(
      id: 3, title: "手沖咖啡濾杯組", price: "NT$680–1,280", rating: "4.9", reviews: 203,
      store: "慢慢廚房", symbol: "cup.and.saucer", hue: 0.07),
    MockProduct(
      id: 4, title: "輕量登山後背包 28L", price: "NT$3,200", original: "NT$3,980",
      store: "山行裝備", symbol: "backpack", hue: 0.38),
    MockProduct(
      id: 5, title: "可調光閱讀檯燈", price: "NT$1,350", rating: "4.4", reviews: 17,
      store: "好好住", symbol: "lamp.desk", hue: 0.14, soldOut: true),
    MockProduct(
      id: 6, title: "麂皮休閒鞋", price: "NT$1,880", rating: "4.7", reviews: 41,
      store: "步行者", symbol: "shoe", hue: 0.55),
    MockProduct(
      id: 7, title: "貓咪跳台三層原木款", price: "NT$2,990", rating: "4.5", reviews: 33,
      store: "喵星選物", symbol: "cat", hue: 0.82),
    MockProduct(
      id: 8, title: "陶瓷保溫杯 480ml", price: "NT$590", original: "NT$790", rating: "4.3",
      reviews: 88, store: "慢慢廚房", symbol: "mug", hue: 0.48),
  ]

  static func rotated(_ offset: Int) -> [MockProduct] {
    Array(products[offset...] + products[..<offset])
  }

  static let blocks = [
    MockBlock(title: "編輯推薦", intro: "這週我們挑的好物", products: rotated(0)),
    MockBlock(title: "新上架", intro: "剛上架的商品", products: rotated(3)),
    MockBlock(title: "限時優惠", intro: "有折扣的商品，售完為止", products: rotated(5)),
    MockBlock(title: "居家好物", intro: "讓家裡更好住", products: rotated(2)),
  ]

  static let categories = [
    MockCategory(
      name: "女裝男裝",
      children: ["上衣", "褲子", "裙子", "洋裝", "外套", "運動服", "睡衣居家服", "襪子", "泳裝"]),
    MockCategory(
      name: "鞋包配件",
      children: ["鞋子", "皮夾手提包", "飾品", "服飾配件", "後背包", "托特包", "行李箱"]),
    MockCategory(
      name: "3C 電子",
      children: ["手機", "手機配件", "平板", "筆電", "耳機", "智慧手錶", "電玩主機", "電子配件"]),
    MockCategory(
      name: "居家生活",
      children: ["家飾", "寢具", "燈具", "收納", "清潔用品", "衛浴用品", "園藝"]),
    MockCategory(name: "廚房餐具", children: ["鍋具烘焙", "廚房工具", "保鮮容器", "廚房家電"]),
    MockCategory(name: "母嬰用品", children: ["童裝", "哺育用品", "尿布", "嬰兒推車"]),
    MockCategory(name: "運動戶外", children: ["健身器材", "露營登山", "單車", "水上運動"]),
    MockCategory(name: "寵物用品", children: ["貓用品", "狗用品"]),
    MockCategory(name: "文具辦公", children: ["文具", "收納歸檔"]),
    MockCategory(name: "玩具遊戲", children: ["積木", "公仔娃娃", "桌遊", "拼圖", "益智玩具"]),
  ]

  static let trending = ["#通勤", "#露營", "#極簡", "#送禮", "#手作", "#貓奴日常"]
  static let recent = ["藍牙耳機", "後背包", "檯燈"]
  static let suggestions = ["耳機", "耳機收納盒", "降噪耳機", "運動耳機"]
}
