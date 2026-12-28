"""Make models/yolox_s_416.onnx from the released yolox_s.onnx (Apache-2.0).

Only the input size changes, 640 -> 416; the weights are the release's own.
Needs `pip install onnx==1.17.0`.

    python make.py yolox_s.onnx yolox_s_416.onnx
"""
import sys

import onnx

model = onnx.load(sys.argv[1])
dims = model.graph.input[0].type.tensor_type.shape.dim
dims[2].dim_value = dims[3].dim_value = 416
# Grid cells at strides 8, 16 and 32: 52*52 + 26*26 + 13*13.
model.graph.output[0].type.tensor_type.shape.dim[1].dim_value = 3549
del model.graph.value_info[:]
onnx.save(model, sys.argv[2])
