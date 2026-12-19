package main

import (
	"context"
	"errors"
	"regexp"

	"github.com/mdp/qrterminal/v3"
)

var pairPattern = regexp.MustCompile(`(?m)^uri: (yartc://pair\?\S+)\s*$`)

// pair shows a one-time link that connects the YaRTC app to the station. The
// code lives for two minutes, so the user can ask for a new one.
func (in *installer) pair(ctx context.Context) error {
	for {
		t := in.target
		out, err := in.remote.Run(ctx, t.bin+" pair"+t.pairArg())
		if err != nil {
			return err
		}
		match := pairPattern.FindStringSubmatch(out)
		if match == nil {
			return errors.New("приёмник не вернул ссылку для сопряжения")
		}
		in.ui.println("\n" + in.ui.paint(bold, "Подключите приложение YaRTC") + " (код действует 2 минуты)")
		if t.server {
			in.ui.println("На сервере должен быть открыт TCP-порт 8789. Отсканируйте QR-код в приложении")
		} else {
			in.ui.println("Телефон должен быть в одной сети со станцией. Отсканируйте QR-код камерой")
		}
		in.ui.println("или вставьте ссылку в приложение:\n\n" + match[1] + "\n")
		if in.ui.tty {
			qrterminal.GenerateWithConfig(match[1], qrterminal.Config{
				Level: qrterminal.L, Writer: in.ui.out, HalfBlocks: true, QuietZone: 2,
			})
			in.ui.println("")
		}
		choice, err := in.ui.choose("Телефон подключён?", "Готово", "Показать новый код")
		if err != nil || choice == 0 {
			return err
		}
	}
}
