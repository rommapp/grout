package muos

import "os"

// eventHooks is the script newer muOS runs user hooks through, for events
// such as startup and shutdown. muOS 2606 has none: it runs startup scripts
// from its User Init Scripts folder and nothing at shutdown.
const eventHooks = "/opt/muos/script/system/hook.sh"

// HasShutdownHook reports a muOS that runs user hooks while it powers off.
func HasShutdownHook() bool {
	info, err := os.Stat(eventHooks)
	return err == nil && !info.IsDir()
}
