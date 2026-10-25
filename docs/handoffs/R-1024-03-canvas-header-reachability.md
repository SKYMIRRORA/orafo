# R-1024-03：窄屏画布顶栏操作可达性

2026-10-25，承接总交接第24组及R-1021-21原320px顶栏余项。已交付第三批master `dc578852` 后的第四批独立窄修；不修改侧栏视觉、按钮动作、生成确认或他人关系/归档源码。

## 复现与修复

旧冻结第三批包实际普通App在1280/390通过，320失败：页面`scrollWidth=320`，但顶栏操作延伸到381px，导出被工作区外层裁掉。进一步用相同键盘回归测试，Tab到最后操作虽能触发浏览器滚动，却把工程标题左缘挤到-53px。旧“整页没有横溢”断言不足以证明每个操作可达；原截图、trace与失败报告均保留。

在原800px以下规则中，让已有`.canvas-top-actions`自己横向滚动并约束纵向溢出。44px按钮、既有148px顶栏、项目名和三个布局行不变，不隐藏或缩小按钮，不把工作区整体滚走。独立审查发现初修会裁外侧焦点环，原预览焦点还超轨道6px；最终将手机焦点环放到按钮内部，并在CanvasTopActions焦点捕获时只校正本轨道的scrollLeft。同步和微任务两次校正都要求目标仍connected、仍为activeElement、仍属于该轨道且确有溢出，关闭/换焦点后不处理，不改焦点、点击动作或其他容器。键盘原生滚动有时不把整个目标带入局部滚动口，单纯CSS scroll-margin/padding的实际反例仍失败；没有将该版当最终通过。本轮未验实体手机。

## 实际验证

正式复现配置为 `e2e/canvas-header.config.ts`，只启动静态HTTP helper 5318，强制API目标为不可用的127.0.0.1:1、关闭自动登录。需显式指定已有绝对冻结包，不能静默回退旧包：

```powershell
$env:ORAFO_HEADER_DIST='C:/path/to/frozen/test-build'
$env:ORAFO_HEADER_PHASE='final'
node node_modules/@playwright/test/cli.js test -c e2e/canvas-header.config.ts
```

- `.local/header-audit/`：首次几何诊断2PASS/1真实320失败，最右381px截图已目视。
- `.local/header-keyboard-original-frozen/`：正式同例在原冻结包仍2PASS/1真实320失败，项目左移-53px。未改阈值或删除坏轮次。
- `.local/header-keyboard-fixed/`：改后首次3PASS，6.364364秒。
- 初修正式配置 `.local/canvas-header/first-limited-pass/` 保留原final目录副本：3PASS/5.988108秒，但只验视口及中心，不能证明完整目标或焦点环可见。独立审查后加严为相对轨道的完整按钮边界及实际outline几何；`clip-proof-old`在390/320真实失败，`focus-rail-proof`修CSS后仍有320真实失败。
- 正式配置最终 `.local/canvas-header/focus-final/results.json`：**3唯一普通App用例PASS，6.834565秒，终端exit0，0skip/retry/flaky/runner errors**。覆盖1280/390/320、故事板与工作流各一次、每视图7项操作，共42次焦点定位，其中36次为原生Tab；逐个检查实际中心命中、完整目标处于轨道内、手机焦点环未被裁、窄屏44px目标、工程标题边界及原未发送文本。三份fixture ledger写入/未处理错误/页面错误均0。各次重复运行不相加为新用例数。
- 320最终操作轨道宽304px、内容373px、最后焦点`scrollLeft=69`，工程始终`left=8/right=312`、页面宽320。390与1280无需横滚；两种视图一致。
- 最终报告SHA256 `cdbc881be8656f423cc0ca71b3b1e94c49caf61ee6e2d1b4048de8bd6b120ce0`。320故事板末项焦点截图已目视，导出与完整内侧焦点环可见，工程标题保持；该截图是静态HTTP夹具普通App，不是主台实拍或用户视觉认可。旧有限报告SHA `3b693b9db790c480687cee452867bb59188a1444870668c95086b9807c38636b`只作初修历史。
- 最终整仓tsc及test模式Vite2743模块构建exit0（已含另合两跳源码）；联合其他新源码由第四批统一复核，不冒称本轮重跑完整4104项。5318随runner停止，无API/worker持久启动。

无数据库、API/worker持久服务、供应商/模型、费用、采用或原件清理。原共享脏树和R12既有合并保持。第三批159普通App是原版冻结包的既有回执；本轮发现与修复单独记账，不能追改成那159例已覆盖此问题。
