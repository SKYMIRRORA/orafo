import { BRAND_EN } from '@/lib/brand';
import type { Idea } from '@/lib/studio';

// Static concept artwork is separate from the user's saved projects and assets.
export const referenceIdeas: Idea[] = [
 { id: 'reference-rain-city', title: '雨夜香港 · 霓虹与生活', category: 'film', label: '电影感', image: '/images/reference-v2/rain-city.webp', author: `${BRAND_EN} · 影像`, duration: '00:42', prompt: '雨夜的香港街头，红色电车穿过霓虹灯与湿润街道。行人撑着伞，蓝色夜光与暖色灯光交错。用全景、人物近景与电车特写，组织一段城市故事。' },
 { id: 'reference-spring-perfume', title: '花开之境 · 香氛视觉', category: 'ad', label: '品牌设计', image: '/images/reference-v2/spring-perfume.webp', author: `${BRAND_EN} · 设计`, duration: '00:15', prompt: '为一款透明粉色香水设计春日视觉。柔和自然光，樱花花瓣与晶莹玻璃，淡粉色与奶油色调，呈现香气、材质和轻盈的春日情绪。' },
 { id: 'reference-future-mobility', title: '静谧出行 · 未来交通概念', category: 'ad', label: '商业视觉', image: '/images/reference-v2/future-mobility.webp', author: `${BRAND_EN} · 视觉`, duration: '00:20', prompt: '白色未来电动轿跑停在极简建筑庭院，棕榈树、浅蓝天空与反射水面。以低机位与侧面特写展现车身的雕塑感，画面干净、明亮、安静。' },
 { id: 'reference-orbital-anime', title: '向更远的地方', category: 'anime', label: '动画短片', image: '/images/reference-v2/orbital-anime.webp', author: `${BRAND_EN} · 动画`, duration: '00:30', prompt: '橙色宇航服的年轻探索者仰望天空，奶油色耳机，橙色云海与深蓝天幕，远方有一颗星球。用手绘动画语言讲述一次满怀期待的启程。' },
 { id: 'reference-move-further', title: '超越昨天 · 运动品牌视觉', category: 'ad', label: '品牌设计', image: '/images/reference-v2/move-further.webp', author: `${BRAND_EN} · 设计`, duration: '00:15', prompt: '黑白运动广告，一位跑者跨上岩石海岸的坡面。高对比摄影、留白、大字 MOVE FURTHER，强调行动的力量与身体线条。' },
 { id: 'reference-imagination-cat', title: '星光森林里的小小冒险', category: 'anime', label: '角色设计', image: '/images/reference-v2/imagination-cat.webp', author: `${BRAND_EN} · 角色`, duration: '00:25', prompt: '一只蓝眼睛的白色小猫，佩戴小星星吊坠，在发光的森林里寻找一封信。细腻绒毛，蓝色与鼠尾草绿色植物，柔和阳光，温暖的动画电影风格。' },
];
