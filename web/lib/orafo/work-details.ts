/** Same sentence rules as backend/internal/harness/work_details.go. */

export type WorkDetail = { label: string; value: string; source: "user_turn" | "missing" | "default" | "policy" };
export type WorkKind = "discuss" | "memory" | "inspect" | "report" | "image" | "film" | "production";
export type WorkSheet = {
  kind: WorkKind;
  outcome: string;
  locked: WorkDetail[];
  ask: WorkDetail[];
  defaults: WorkDetail[];
  next: string;
  checks: string[];
};

const imageRequestRe = /出图|(?:画|生成|制作|做|出)(?:一|两|二|三|四|五|六|七|八|九|\d+)?(?:张|幅)(?:图片|画面|图)?/;
const imageNegatedRe = /(?:不要|先不要|先别|不用|不必|不需要|禁止)[^。；！？!?]{0,12}(?:出图|画|生成图|制作|做图)|(?:^|[，。！？\s])别(?:再)?(?:出图|画|制作)/;
const imageDiscussRe = /(?:讨论|聊聊|分析一下|如果|假如)[^。；！？!?，,]{0,16}(?:画一张|画一幅|出图|生成一张|制作一张|制作一幅)/;
const imageFillerRe = /为当前卡|给当前卡|给这张卡|麻烦你|帮我|请|一下|这张卡|当前卡|这张图|为当前|给当前|给这张|吧|呢/;
const imageNoiseRe = /[!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~，。！？、；：""''「」『』（）()[\]【】\s]+/;
const manyImagesRe = /(?:[2-9]|[1-9]\d+|两|二|三|四|五|六|七|八|九|多|几)(?:张|幅)/;
const oneImageRe = /1张|一张|一幅/;
const shotRe = /第(?:\d{1,2}|[一二三四五六七八九十两]{1,3})(?:个镜头|个分镜|镜)/;
const onlyShotRe = /只改|只动|其余不动|其余保持|其他镜不动|别的镜不动|别动其他|不要动其他|其他镜头保持|其他镜保持/;
const durationRe = /\d+\s*(?:秒钟|分钟|秒)|(?:三十|六十|九十|十)\s*(?:秒钟|分钟|秒)/;
const deliverRe = /导出成片|做成片|出片|(?:做|生成|出)一条[^。！？!?]{0,16}(?:短剧|漫剧)|(?:生成|制作)(?:一部)?(?:短剧|漫剧)/;
const memoryRe = /记住|记下来|记着|忘记|忘掉|遗忘|删除记忆|保存偏好|更新偏好/;
const inspectControlRe = /停止|暂停|继续|恢复|取消|结束|\b(stop|pause|continue|resume|restore|restart|cancel)\b/i;
const inspectNegativeRe = /(?:不要|别|无需|不必|不用|不需要|禁止)[^。；;.!?！？]{0,32}(?:检查|检验|核验|inspect)|\b(?:don't|dont|do\s+not|never|no|without|not)\b[^。；;.!?！？]{0,80}\binspect(?:ion|ing)?\b/i;

function blank(): WorkSheet {
  return { kind: "discuss", outcome: "", locked: [], ask: [], defaults: [], next: "", checks: [] };
}

export function compileWorkSheet(input: string): WorkSheet {
  const text = input.trim();
  const sheet = blank();
  if (!text) {
    sheet.outcome = "还没有写下要做的事";
    sheet.next = "先写这一轮要完成的结果。";
    sheet.checks = ["没有请求，不调用工具。"];
    return sheet;
  }
  if (memoryRe.test(text)) fillMemory(sheet);
  else if (inspectIntent(text)) fillInspect(sheet, text);
  else if (reportRequested(text)) fillReport(sheet);
  else if (imageRequested(text)) fillImage(sheet, text);
  else if (onlyShotRe.test(text)) fillFilm(sheet, text);
  else if (deliverRe.test(text)) fillProduction(sheet, text);
  else fillDiscuss(sheet, text);
  return sheet;
}

export function workSheetAllowsTool(sheet: WorkSheet, name: string): boolean {
  if (name === "image_propose") return sheet.kind === "image" && sheet.ask.length === 0;
  if (name === "sandbox_inspect") return sheet.kind === "inspect";
  return true;
}

function inspectIntent(text: string): boolean {
  const normalized = text.replaceAll("’", "'");
  if (inspectControlRe.test(normalized) || inspectNegativeRe.test(normalized)) return false;
  const action = normalized.includes("检查") || normalized.includes("检验") || normalized.includes("核验") || /\binspect(?:ion|ing)?\b/i.test(normalized);
  const subject = normalized.includes("素材") || normalized.includes("视频") || normalized.includes("音频") || normalized.includes("配音") || /\bmedia\b/i.test(normalized);
  return action && subject;
}

function imageRequested(text: string): boolean {
  return !imageNegatedRe.test(text) && !imageDiscussRe.test(text) && imageRequestRe.test(text);
}

function reportRequested(text: string): boolean {
  return !inspectIntent(text) && (text.includes("报告") || text.includes("原检查"));
}

function stripAll(text: string, pattern: RegExp): string {
  return text.replace(new RegExp(pattern.source, "g"), "");
}

function imageSubjectMissing(text: string): boolean {
  const cleaned = stripAll(stripAll(stripAll(text, imageRequestRe), imageFillerRe), imageNoiseRe);
  return cleaned.length === 0;
}

function shotLabel(text: string): string {
  return shotRe.exec(text)?.[0] ?? "";
}

function ratioValues(text: string): string[] {
  const found: string[] = [];
  if (text.includes("竖屏") || text.includes("9:16") || text.includes("9比16")) found.push("竖屏");
  if (text.includes("横屏") || text.includes("16:9") || text.includes("16比9")) found.push("横屏");
  if (text.includes("方图") || text.includes("1:1") || text.includes("1比1")) found.push("方形");
  return found;
}

function styleValue(text: string): string {
  return ["手绘", "水彩", "写实", "扁平", "像素", "水墨"].filter((item) => text.includes(item)).join("、");
}

function clipText(text: string, n: number): string {
  const runes = [...text.trim()];
  return runes.length <= n ? runes.join("") : `${runes.slice(0, n).join("")}…`;
}

function fillMemory(sheet: WorkSheet) {
  sheet.kind = "memory";
  sheet.outcome = "让这句偏好留到个人记忆里，由你确认";
  sheet.next = "说明可以在个人记忆面板审阅。这一轮不制作，也不新建检查。";
  sheet.checks = ["不声称已经记住、已经忘记或已经改了偏好。", "不准备图片提案，不新建素材检查。"];
}

function fillInspect(sheet: WorkSheet, text: string) {
  sheet.kind = "inspect";
  sheet.outcome = "核对当前项目里真实素材的技术测量";
  sheet.locked = [{ label: "测量范围", value: "文件身份、摘要、类型、字节、时长、宽高、音视频流数量、接触表布局", source: "policy" }];
  sheet.next = "先读取当前项目的素材，只用真实编号发起检查。没有编号就说明还没定位到文件。";
  if (imageRequested(text)) sheet.next += "出图另说一次，这一轮不准备提案。";
  sheet.checks = ["排队或受理不是检查完成。", "只有 ready 的报告能引用测量值。", "不补码率、编码、帧率、响度、转录、剧情或配音分配。", "不发明素材编号。"];
}

function fillReport(sheet: WorkSheet) {
  sheet.kind = "report";
  sheet.outcome = "读已经完成的检查报告";
  sheet.next = "读取原检查报告。没有原编号时先查当前项目的运行记录。不新建检查。";
  sheet.checks = ["只引用 ready 报告里的测量。", "不新建检查，也不把未测量项目说成已核对。"];
}

function fillImage(sheet: WorkSheet, text: string) {
  sheet.kind = "image";
  sheet.outcome = "为当前指定对象准备一张待审图片";
  sheet.locked = [{ label: "用户原话", value: clipText(text, 180), source: "user_turn" }];
  const ratios = ratioValues(text);
  if (manyImagesRe.test(text)) sheet.ask = [{ label: "张数", value: "这一轮只能准备 1 张。先说做哪一张。", source: "missing" }];
  else if (ratios.length > 1) sheet.ask = [{ label: "画幅", value: "画幅写了不止一种。这一张用哪一种？", source: "missing" }];
  else if (imageSubjectMissing(text)) sheet.ask = [{ label: "画面", value: "这一张画什么？先说画面，再准备提案。", source: "missing" }];
  else if (onlyShotRe.test(text) && !shotRe.test(text)) sheet.ask = [{ label: "镜头", value: "要改哪一镜？其他镜先不动。", source: "missing" }];
  if (!manyImagesRe.test(text)) {
    if (oneImageRe.test(text)) sheet.locked.push({ label: "张数", value: "1 张", source: "user_turn" });
    else if (sheet.ask.length === 0) sheet.defaults.push({ label: "张数", value: "未写张数，本轮按 1 张", source: "default" });
  }
  if (ratios.length === 1) sheet.locked.push({ label: "画幅", value: ratios[0], source: "user_turn" });
  else if (ratios.length === 0 && sheet.ask.length === 0) sheet.defaults.push({ label: "画幅", value: "未写明，沿用提案给出的尺寸", source: "default" });
  const style = styleValue(text);
  if (style && !imageSubjectMissing(text)) sheet.locked.push({ label: "风格", value: style, source: "user_turn" });
  const shot = shotLabel(text);
  if (shot) sheet.locked.push({ label: "镜头", value: `只处理${shot}`, source: "user_turn" });
  sheet.checks = ["提案还没有开始生成，确认前不会制作。", "提示词保留用户原话里的画面要求。", "这一轮只有 1 张。", "不宣称已经采用。"];
  sheet.next = sheet.ask.length ? "先问这一句。得到回答前不准备提案。" : "当前范围有指定对象时，准备一张待审提案。没有打开项目或没有指定对象时，先说明缺哪一个，不编造目标。";
}

function fillFilm(sheet: WorkSheet, text: string) {
  sheet.kind = "film";
  sheet.outcome = "只处理用户点名的镜头";
  sheet.checks = ["只动点名的那一镜。", "不把其他镜说成已经改完。", "这一轮不出图。"];
  const shot = shotLabel(text);
  if (shot) {
    sheet.locked = [{ label: "镜头", value: `只处理${shot}`, source: "user_turn" }];
    sheet.next = `先读当前项目里${shot}的现有文字，说明这一步改的是描述，还是还要新的候选。不直接出图。`;
    return;
  }
  sheet.ask = [{ label: "镜头", value: "要改哪一镜？其他镜先不动。", source: "missing" }];
  sheet.next = "先问这一句。得到镜号前不改文，也不出图。";
}

function fillProduction(sheet: WorkSheet, text: string) {
  sheet.kind = "production";
  sheet.outcome = "把短剧收成能拍的规格";
  sheet.checks = ["时长按这一轮写明的值。", "这一轮不出图，也不导出成片。"];
  const duration = durationRe.exec(text)?.[0]?.trim() ?? "";
  if (duration) {
    sheet.locked.push({ label: "时长", value: duration, source: "user_turn" });
    sheet.next = "按这个时长整理人物、场景和镜数。这一轮不出图、不出成片。";
  } else {
    sheet.ask = [{ label: "时长", value: "先定时长：30 秒、60 秒或 90 秒。这一轮不出图。", source: "missing" }];
    sheet.next = "先问时长。没有时长不开始制作。";
  }
  const shot = shotLabel(text);
  if (shot) sheet.locked.push({ label: "镜头", value: shot, source: "user_turn" });
}

function fillDiscuss(sheet: WorkSheet, text: string) {
  sheet.kind = "discuss";
  sheet.outcome = "把这件事说清楚，并指出下一步";
  sheet.next = "需要事实时读取项目列表或当前项目。讨论本身不制作，也不新建检查。";
  sheet.checks = ["项目、卡片、素材和运行状态只引用工具回执。", "不宣称已经生成、已经采用或已经检查完成。"];
  const shot = shotLabel(text);
  if (shot) {
    sheet.locked = [{ label: "镜头", value: shot, source: "user_turn" }];
    sheet.next = `先读当前项目里${shot}的现有内容。不改其他镜，不出图。`;
  }
}
