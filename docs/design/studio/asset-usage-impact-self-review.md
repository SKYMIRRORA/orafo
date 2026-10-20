# 素材影响 UI 设计与自审记录

2026-09-21。使用内置 `image_gen.imagegen`，先阅读imagegen技能，再查官方Frame.io/Adobe/W3C参考。12次生成的每份原路径、提示词、图片尺寸和SHA均记在 `asset-usage-impact-generation-record.json`；已验证全部项目内拷贝SHA与原图一致。未用供应商接口或CLI替代。

## 采纳与修订

- desktop-v1 / mobile390-v1-v2：旧的采用/固定/候选总计不再匹配实施DTO，作废并重画。最终desktop-v2、390-v3使用服务器全扫location/dependency/inventory；库存含原件+所有Take。
- mobile320-v1-v2：复合画板比例不准，折算按钮偏小，拒绝当320适配证据。最终mobile320-v3使用已看的真实320×740截图作为单屏参考，单列显示第二项目的同字节独立身份，后续内容自然滚动。
- identity320-v1：完整UUID和64位SHA分行且独立复制；实际产品明确原件属于项目，分支仅是当前查看上下文。
- states-v1：loading不报0；partial显式未知覆盖；空位置保留库存；409禁定位并首查；403不泄漏旧身份；offline旧数据不可定位。
- controls-v1：全部7业务kind与额外branch方案计数来自服务端；完整notScanned；Asset位于项目，Take才属于分支；分数源出点不转浮点丢精度。
- location-session-v1：只批准新增窄横幅/移动纵排/归档、未知提交、失效三态。背景旧项目文字和仍亮的旧写按钮属于重采样局限，不照抄。具体session接线由Entity代理实现并验证0自动提交。

Root已逐张亲看并批准上述7张最终图的局部布局。生成图任何小X/紧凑按钮或画板比例都不作为实际DOM几何证据；实际min44由native浏览器rect验证。主稿假定的Clip名字统一改成真实实体标题+短resourceID，Take vN统一改成Take修订N。首片没有品牌来源证明控件；caption/history等显式未扫。

## 实施与实际评审

Root独立真实native主链11张截图已经通过，路径 `../evidence/asset-impact-root-pixels-2026-09-21T12-50-45-128Z/`。Canvas代理后续状态harness的第一轮发现分页错误通知未自动进入视口，已加错误焦点恢复并重验，最终见 `../evidence/asset-impact-ui-states-2026-09-21T13-04-40-418Z/`。手机画面可读、没有水平溢出；错误/空/权限状态仍以该目录实际截图为最终产品证据，生成图仅是设计审批。

需求仍为partial，不把此片只读清单当全项目替换、授权证明、可删除判断或PF18.4整体完成。
