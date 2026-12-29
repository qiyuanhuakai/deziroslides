# 内存和绘制诊断

[English](#english) · [画布操作](workspaces.md) · [返回首页](../README.md)

在「设置 → 性能诊断」中单击「记录操作」，完成切页、编辑、试播或保存。再次打开诊断，停止记录，选择「复制诊断数据」。记录只在本机进行，保留最近 90 个采样点（每 2 秒一次）和 240 帧绘制记录。报告包含画布尺寸、显示比例、工作区、文稿规模和计数，不含文稿正文、素材名、路径或截图。记录停止后不逐帧采集。

## 怎么读这些数

- **进程**　Windows 任务管理器中的私有工作集反映进程独占的驻留页。总工作集还包含共享页。私有提交量包括已提交但当前没有驻留的页。Linux 可读取 RSS、PSS 和私有驻留量时分列显示。没有可靠读数的项留空。
- **Go 运行时**　最近一次垃圾回收后的存活量、当前分配量、仍由运行时保留的内存口径不同。释放引用后，可复用的页可能稍后才会退还给系统。判断持续增长时要比较多次相同操作后、相同空闲时长的读数。
- **图片和缓存**　按内容和所需尺寸共享解码结果。使用中的、可淘汰的和正在分配的资源分开计数。当前绘制仍引用的资源会保留。后台按使用时间回收冷项，同一轮切页里复用过的内容保留得较久。超出预算时优先减少预取并逐出冷项。高分辨率原图仍可用于裁切和导出。
- **边界**　缓存字节含估算值，部分已计入 Go 和进程内存。GPU 驱动、系统绘制表面、原生字体、JS 运行时及硬件编解码器无法逐项精确归属。这些数字会重叠，不能相加。计时描述编辑器处理一次绘制所花的时间，无法代表显示器实际点亮的时间。

## 密集动画

测试放映时，固定显卡、窗口分辨率和显示缩放，分别记录单窗口和带演讲者视图的结果。每轮走同一条路线，包含正放、中途暂停并继续、倒放和退出。分别比较连续播放的帧间隔、暂停恢复时的首帧、每轮结束时的私有工作集。60 帧每秒对应约 16.7 毫秒的间隔，计算平均值时要排除主动暂停的时间。

放映会优先绘制观众窗口。连续播放跟不上时，演讲者的当前画面会暂缓刷新。下一步的静态预览按窗口的实际像素大小在后台绘制，同一时间只绘制一张。快速切页时丢弃过期结果，保留最新请求。视频、时钟和分栏等需要实时状态的预览仍在窗口中绘制。诊断中的 `NextPaintUS` 统计窗口绘制耗时，`NextRasterUS` 和 `NextRasters` 分别统计静态预览在后台的绘制耗时和次数。

密集页面按需准备对象的运动轨迹、层级和镜头。可复用的淡入淡出和变形转场会预先解析两侧的对应关系，逐帧只更新变化的属性。遇到交互覆盖、依赖移动端点的连线等情况，自动交回通用求值器。当前步骤的轨迹缓存可以跨过长暂停，仍受原有字节预算约束。退出放映后再等几秒，便于观察回收结果。

## English

In **Settings → Performance**, start a trace, reproduce the behavior and reopen the dialog. Stop the trace and copy diagnostics. The last 90 samples at two-second intervals and 240 paint records stay local. The report omits text, asset names, paths and screenshots. Frame timing ends at application paint, before display scanout.

For dense motion, keep the GPU, resolution and scale fixed. Test the audience window alone and with the presenter view. Record forward and reverse frame intervals separately from the first frame after a pause, and compare memory at the same point in each run. Under load the presenter preview can refresh less often to prioritize the audience. The next static frame is rendered in the background at the preview's physical size. Only one job can be in flight. Stale results are discarded. Live media, clocks and panels continue to render on the window thread. `NextPaintUS` measures work in the window. `NextRasterUS` and `NextRasters` report time and count for background previews.

Dense slides can reuse prepared motion, projection and layer data. Supported fades and morphs resolve object correspondence once. Runtime overrides and moving connector endpoints use the general evaluator. Current-step stroke masks can survive a long pause within the existing byte budget.

Resident pages, private commit, the last live Go heap, reserved memory and cache estimates overlap. Do not add these values. The cache distinguishes active, evictable and in-flight resources. The editor shares decoded pixels across windows, protects pending draws and ages out cold entries faster during idle periods. Driver, system surface, native font, JS and codec allocations cannot be fully attributed. Compare repeated runs at the same point in the workflow.
