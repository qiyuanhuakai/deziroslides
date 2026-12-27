# 离线 HTML 的点线绘制

单文件和目录导出共用播放器，重新导出旧文稿即可生效。已经发出去的 HTML 含有旧播放器，需要替换。原生放映和导出 PNG、MP4 的逐帧绘制不使用这里的实时预算。

## 绘制与交互

每次刷新用一次放映时钟采样，按当前步骤和相邻步骤的动作、投影覆盖面积、滤镜和近期耗时评估负载。简单页面保留 DOM/SVG。密集场景中，连续且兼容的点、矩形短线和折线描边使用 Canvas 2D 批量合成。遮挡关系以投影后的层序为准。文字、遮罩、复杂外观、部分透视或控件会分隔绘制区间。各区间分开绘制，原 DOM 对象保留标识、焦点、语义和点击区域。

同一帧的元素、相机和轨迹使用同一份几何。连续画面复用静态层和路径，变动的层先在离屏画布上完成，再一次覆盖前台，包括替换原有透明像素。粒子优先使用 WebGL 2 帧缓冲，兼容模式使用 Canvas 2D。两个接口都不可用时按同一批几何绘制 SVG。重新获得上下文、改变窗口大小或像素比时，按当前时间重绘。一帧内的求值和提交同步完成，没有异步旧帧回写队列。

长时间低于 26 帧/秒时，先降低辉光、模糊和装饰拖尾的成本，再按固定种子减少装饰粒子。连续三个 1.5 秒窗口达到 48 帧/秒后逐档恢复。数据点、相机、切片透明度和放映时间不随档位改变。活动视口按大小分配像素，各比较栏共享上限。离开后释放画布与纹理。浏览器合成器、驱动内部缓存和图片解码另计。

## 在开发者工具里定位

- `#screen .frame` 上的 `data-frame-seq`、`data-target-ms`、`data-position-ms`、`data-step-index` 与 `data-serial` 标识最近一次提交。减少动态效果时，目标画面可以采用端点，放映时间仍按原轨迹推进。
- `data-eval-ms`、`data-paint-ms` 和 `data-commit-ms` 分别统计采样与几何计算、舞台绘制和批量图层提交的主线程耗时。浏览器合成、GPU 执行与屏幕刷新延迟无法从这些数值推算。
- `data-buffer-bytes` 估算活跃点线、粒子画布和批数据的字节数。`data-dropped` 记录合并的重复重绘请求，`data-quality` 记录装饰档位。
- `.stage` 上的 `data-dense-backend`、`data-batched-count`、`data-reused-layers`、`data-layer-reason` 记录内容层。`data-backend` 和 `data-fallback` 记录粒子层与降级原因。
- 回归测试用 [dense.spec.ts](../frontend/tests/dense.spec.ts) 检查浏览器最终合成像素、遮挡、倒放、缩放和目录版画布故障恢复。[motion.spec.ts](../frontend/tests/motion.spec.ts) 覆盖粒子后端切换。正常放映不截取观众画面。

## Offline playback

Re-export existing decks to update the embedded player in either delivery format. Dense points, bars and traces share depth-ordered surfaces while individual elements retain focus and hit testing. A slow frame can reduce decorative effects. It leaves authored timing, camera motion and data points intact.

The frame attributes above report the last submitted sample, main-thread timing, estimated backing bytes, coalesced redraws and decorative quality. The stage attributes identify active layers and fallback reasons. Browser compositing time, driver allocation and display latency are outside these measurements. Pixel comparisons run only in tests.
