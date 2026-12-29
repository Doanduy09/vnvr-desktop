# Choose the AI for each camera

Turn on AI for a camera and it works straight away: VNVR detects **people and vehicles** with its built-in **YOLOX-s 416** model, with nothing to set up. This page is for when you want to detect something else, or want cameras to use different models.

## What should this camera detect?

Open **Monitoring › Cameras** and click the camera's AI settings button.

The switch at the top turns AI on for this camera. While it is off, the settings below are hidden but kept.

1. Three tabs: what to detect, zones and counting lines, rules.
2. What the camera reports. Click one to turn it off or on again.
3. The model in use. Choose another one here to change it.
4. **Detect something else** opens the list below.

1. Type what you are looking for, such as "phone" or "dog".
2. **Things**: a model on this computer watches all the time. When no model here knows it, the item says **From the market** and its size. Click it to read about the model and install it; VNVR adds it to the camera.
3. **Situations**: a model of an AI provider looks at a picture from time to time and answers a question, such as whether someone is asleep. You need an API key of that provider.

Then click **Save**. Several models can run at once on one camera: up to 4 models and 4 questions.

## Give each zone its own model

1. In the **Zones and counting lines** tab, click **Add zone**, draw it and name it.
2. Go back to **What to detect**. For each model, choose **Whole picture** or the zones it looks after.

For example, YOLOX-s watches the whole picture for people and vehicles while a phone model watches only the "Desk" zone. A model with zones gets an enlarged picture of them, so it sees small things better.

Very small things, such as a phone in a hand, also need **Look for small things**: VNVR then analyses the camera's sharper main stream, which needs more CPU and network.

If you delete a model's only zone, the model is removed from the camera. It does not start watching the whole picture by itself.

To have VNVR do something when it detects, such as play on a speaker or send a message, see [Scenarios](scenarios.md).

## The models on this computer

**Settings › AI › Models on this computer** lists every model and how many cameras use it.

1. **Add a model** from the market, this computer or a link.
2. **Update** when the market has a new version. VNVR does not update by itself.
3. AI providers are in **Settings › AI › AI providers**.

Two models are built in:

| Model | When to use it |
|---|---|
| **YOLOX-s 416** | The default. Sees better, above all at night and far away. |
| **YOLOX-Nano 416** | Much lighter on a CPU, but misses more. On a computer with only a CPU the default switches to it by itself. |

**Use by default** changes the model of every camera without a choice of its own.

## Add a model from the market

The [model market](https://github.com/vnvr-app/vnvr-market) is where people share models. Each one was run and reviewed, and its licence allows use at work.

1. Four ways to add a model.
2. Search by name or by what the model finds.
3. Click a model to read about it first.

1. Version, size, licence and author. Its training data and known limits are on this page too.
2. Read and tick the responsibility box.
3. **Install this model**. VNVR downloads it, compares its checksum and tries it before keeping it.

The market confirms that a model runs, not how well it detects. Try it on one camera first.

## Add your own model

1. Drop a folder or `.zip` file, or click a button to choose one. If the pack is online, open the **From a link** tab and paste an `https://` address that downloads the `.zip` itself, up to 500 MB.
2. Tick the responsibility box, then click **Check and add**.

VNVR checks the description, opens the model and runs it once. Only a model that passes is saved; otherwise the reason is shown.

### Make a model pack

A pack is a folder with two files: the model as ONNX and a description, `vnvr-model.json`. VNVR reads YOLOX, YOLOv5, YOLOv8 and YOLO11.

An example for a YOLOv8 model that finds phones, with 640 × 640 input:

```json
{
  "schema": 1,
  "id": "phones",
  "name": "Phone finder",
  "version": "1.0.0",
  "license": "The model's licence",
  "file": "model.onnx",
  "format": "yolov8",
  "input": { "width": 640, "height": 640 },
  "labels": ["phone"],
  "classes": { "phone": "phone" },
  "threshold": 0.35
}
```

- `labels`: the label names, in the order used in training.
- `classes`: which labels are reported, and the name VNVR shows. Names use lower-case letters, digits, `-` and `_`.
- `threshold`: the least confidence. Raise it if there are many false alarms.
- Original YOLOX models also need this in `input`: `"color": "bgr", "scale": 1, "letterbox": "topleft"`.

Zip the two files to pass the pack on to someone. Every field is in the [technical reference](../../reference/ai-detectors.md).

### You are responsible for the models you add

That covers their licence, where they come from, what they detect and what is done with the results. Many YOLO models are under AGPL-3.0, which has conditions for business use. Only add models from sources you trust. If you monitor staff, tell them and follow the rules where you are.

## Share your model in the market

1. Put the `.onnx` file at a lasting `https://` address, such as a GitHub Release or Hugging Face.
2. Fork [vnvr-market](https://github.com/vnvr-app/vnvr-market) and add a folder `models/<id>/` with `vnvr-model.json`, `market.json` and `README.md`. Copy an existing model to start from.
3. Open a pull request. The model is downloaded, compared with its checksum and run; anything wrong is spelled out.
4. A reviewer reads it and merges. Minutes later it is in everyone's app.

The market takes licences that allow business use, such as Apache-2.0 or MIT, not AGPL, GPL or non-commercial ones. The full requirements are in the [market's guide](https://github.com/vnvr-app/vnvr-market#readme).

## Ask an AI provider

Some situations are hard to train a model for: asleep at work, a door left open, someone lying on the floor. The model of an AI provider, such as Claude or Gemini, can answer a question about them. It **looks at single pictures from time to time and does not watch the video**, so anything between two questions is missed.

### Add an AI provider

1. Choose the provider: **Claude**, **Google Gemini**, **OpenAI**, **OpenRouter**, **Google Cloud Vision**, or a server of your own that speaks the OpenAI API, such as Ollama or LM Studio.
2. Paste the API key. **Get a key** opens the right page of the provider. The key is kept locked on this computer.
3. The most pictures a day, for all cameras together. After that VNVR stops asking until the next day, so the cost stays within what you planned.

For Claude you also choose one of three models: Haiku costs least, Opus sees the most and costs the most, Sonnet is in between. For other providers, enter the name of a model that can read pictures.

Google Cloud Vision only finds objects by their English names; it does not answer questions.

### Ask about a camera

In the camera's AI settings, click **Detect something else** and choose one under **Situations**, or **Your own question**.

1. Ready-made questions. Change them as you like, as long as "yes" is what you want to hear about.
2. The name of the event, how often and when to ask, and which part of the picture is sent.
3. **Send one picture and try** shows the answer before you save.

Click **Continue**, read what is sent where, click **Agree**, then **Save** the camera's settings.

A "yes" becomes an event with its picture. While the answer stays "yes", no new event is made. The AI can be wrong, so look at the picture before you act on it.

### Where pictures go

Pictures leave the computer only for the cameras and hours you ask about. Turning AI off for a camera also stops its questions. How long the provider keeps them and what it charges is in its own terms. If you choose one zone, only that part is sent. Models on this computer send nothing out.

## How much a computer can run

Each model on each camera counts: a camera with 2 models counts as 2 cameras. The **Monitoring** page warns when that is more than the computer is expected to handle. Models that look only for things other than people and vehicles run about 2 to 3 times a second, to save work. Questions to an AI provider take almost nothing.

If a model fails or answers slowly, the others go on. The error is shown under the camera's name and VNVR tries again by itself.

## Remove a model

Click the bin in **Settings › AI › Models on this computer**. If the model is the default or a camera uses it, choose another one there first. Past events and their pictures are kept.

## When something goes wrong

| You see | What to do |
|---|---|
| The market cannot be reached | Check the internet connection. VNVR still shows the last list. |
| A model does not load | Read the reason shown. It is usually a wrong `format`, a wrong input size or missing labels. |
| The AI provider refused, 401 or 403 | The key is wrong or expired. Click **Change** at the provider and paste a new one. |
| The day's pictures are used up | Ask less often, narrow the hours, or raise the daily maximum. |
| Many false alarms | Lower **Sensitivity**, limit it to a zone, or make the question more exact. |
