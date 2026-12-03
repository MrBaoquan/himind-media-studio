# 本机字幕识别运行时准备方案

沿用现有com.himind.media-ai，不新增扩展、不修改AI服务配置、不使用付费Provider。已通过18181 production只读确认：media.ai.runtime.status和media.ai.models可用，但Whisper二进制及模型未安装。创作台后续可复用该本地作业完成对白/歌词识别，再进入现有校正/原子添加/Undo/保存重开路径。

计划仅调用现有media.ai.runtime.install，输入models:[small]。落点为C:/Users/mrma6/AppData/Local/HiMindAgent/plugin-data/com.himind.media-ai/runtime，属于工作区外；同一长任务task.md授权段要求工作区外写入需确认。尚未安装或下载。

锁定whisper.cpp b5454，whisper-blas-bin-x64.zip为21715607字节，SHA256 b1158bd10edf92c9799149a6fc5d3e58da3f495241d6fb3423088130e88ffbf3；small模型487601967字节，SHA256 1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b。下载合计约486MiB，解压与临时文件需额外空间，使用MIT许可。插件现有安装器按锁定SHA验证。

二进制主源https://github.com/ggerganov/whisper.cpp/releases/download/b5454/whisper-blas-bin-x64.zip，备用ghfast.top；模型源hf-mirror.com/ggerganov/whisper.cpp/resolve/main/ggml-small.bin，备用huggingface.co。调用过程仅获取这些依赖，不上传创作音频。真实识别将针对已授权测试音频，并保留识别原始时间码。

当前工作不依赖这项确认，继续完成457只读交接校验及其他可独立验收项。确认后再安装并开发本机识别适配；安装不意味着识别质量或CG07已通过。
