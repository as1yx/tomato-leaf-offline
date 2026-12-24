// Scene stages of the demonstration.
export const STAGE_COUNT = 8;

export const STAGE_TITLES = [
  "原叶",
  "裁剪",
  "通道",
  "展开",
  "像素",
  "卷积",
  "特征",
  "判定",
];

export const STAGE_TEXT = [
  "真实的叶片照片。拖动场景旋转视角，滚轮缩放。",
  "短边居中正方形裁剪，线性缩放到 224×224，写入模型输入。",
  "从模型输入读取真实像素，生成 R、G、B 三个通道纹理。",
  "三个通道沿纵深展开为三层，拖动查看每一层的响应。",
  "图片局部放大为像素网格，数值是真实像素。",
  "三维卷积核沿输入滑动，逐格相乘求和写入输出（原理示意）。",
  "MobileNetV2 逐层提取特征（示意特征图，非真实网络激活）。",
  "一级健康模型与二级枯萎/病变模型的级联判断，分数为实测值。",
];

// One stage holds the shared data of the current sample.
export interface StageContext {
  stage: number;
  playing: boolean;
  phase: number;
  hover: [number, number] | null;
  setHover: (value: [number, number] | null) => void;
  pause: () => void;
  // Focus an object when the user taps it.
  focus: (name: string | null) => void;
  focused: string | null;
}

export const LABEL_NAMES: Record<string, string> = {
  healthy: "健康",
  wilt: "枯萎",
  lesion: "病变",
};
