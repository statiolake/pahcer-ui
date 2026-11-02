// Called from Go on any thread; each hands its work to the main thread.
void puiRun(void);
void puiOpenWindow(int id, const char *title, const char *url, const char *frameName);
void puiFocusWindow(int id);
void puiShowError(const char *message);
void puiChooseDirectory(void);
void puiTerminate(void);
void puiEvaluate(int id, const char *script);
void puiSnapshot(int id, const char *path);
